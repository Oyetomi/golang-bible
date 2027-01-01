package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"

	"meridian/internal/disputes/httpapi"
	"meridian/internal/messaging"
	"meridian/internal/notify"
	"meridian/internal/outbox"
	"meridian/internal/pgtest"
)

// The exam needs parts that can die, so each of them is a process of its own. They're all
// this same test program. A paper in the environment tells it what to play.
const examPaper = "DISPUTESD_EXAM_PAPER"

type paper struct {
	Role    string // program, broker or database
	Address string // where it answers
	Folder  string // where it keeps its files

	// For the program.
	Database, Broker, Network, Mail, Tokens string
	Archive                                 string // only one copy keeps the archive
	Hasty                                   bool   // see hasty

	Began time.Time     // when the exam began. Before that, the clock stands still
	Calm  time.Duration // how long after that nothing dies any more
	Slow  float64       // how much longer everything takes on this computer. See setClock
}

// While parts die, a day of the exam takes a second and a half. So a database that needs
// a second to come back was away for most of a day. Then the days get shorter: we only
// wait for the last deadlines.
const (
	roughDay = 1500 * time.Millisecond
	calmDay  = 250 * time.Millisecond
)

// firstDay is the moment at which each exam begins.
var firstDay = time.Date(2027, time.May, 3, 9, 0, 0, 0, time.UTC)

// now is the exam's clock. It's the same in every process.
func (p paper) now() time.Time {
	real := time.Duration(max(0, float64(time.Since(p.Began))/p.Slow))
	rough, calm := min(real, p.Calm), max(real-p.Calm, 0)
	days := float64(rough)/float64(roughDay) + float64(calm)/float64(calmDay)
	return firstDay.Add(time.Duration(days * float64(24*time.Hour)))
}

func init() {
	text := os.Getenv(examPaper)
	if text == "" {
		return
	}
	var p paper
	err := json.Unmarshal([]byte(text), &p)
	if err == nil {
		switch p.Role {
		case "program":
			go leaveWithExam(func() {})
			err = p.playProgram()
		case "broker":
			go leaveWithExam(func() {})
			err = p.playBroker()
		case "database":
			err = p.playDatabase()
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// leaveWithExam ends this process when the exam has ended, for whatever reason: then
// the other end of our input closes.
func leaveWithExam(first func()) {
	_, _ = io.Copy(io.Discard, os.Stdin)
	first()
	os.Exit(3)
}

// playProgram is what main does, with a fast clock and short pauses.
// real is how long something takes here that takes d on a quick computer.
func (p paper) real(d time.Duration) time.Duration {
	return time.Duration(float64(d) * p.Slow)
}

func (p paper) playProgram() error {
	tokens, err := httpapi.ParseTokens(p.Tokens)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", p.Address)
	if err != nil {
		return err
	}
	with := settings{
		databaseURL: p.Database, natsURL: p.Broker, tokens: tokens, now: p.now,
		log:          slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		mail:         postman{p.Mail},
		networkURL:   p.Network,
		networkKey:   "exam",
		archiveDir:   p.Archive,
		archivePause: 20 * time.Millisecond, archiveEvery: 50 * time.Millisecond,
		networkEvery: 50 * time.Millisecond, boardEvery: 50 * time.Millisecond, chaseEvery: 50 * time.Millisecond,
		brokerOpts: messaging.Options{AckWait: p.real(time.Second), RetryAfter: 50 * time.Millisecond, LongestPause: 500 * time.Millisecond},
		outbox:     outbox.Options{Every: 50 * time.Millisecond, RetryAfter: 20 * time.Millisecond, LongestPause: 200 * time.Millisecond},
	}
	if p.Hasty {
		broker, err := messaging.Connect(context.Background(), p.Broker, with.brokerOpts)
		if err != nil {
			return err
		}
		with.pub = hasty{broker}
	}
	return run(context.Background(), ln, with)
}

// hasty is a mistake that we make on purpose. It says that a message is safe before the
// broker has said so.
type hasty struct{ to messaging.Publisher }

func (h hasty) Publish(ctx context.Context, m messaging.Message) error {
	go func() { _ = h.to.Publish(context.WithoutCancel(ctx), m) }()
	return nil
}

// A postman brings letters to the exam's mail server.
type postman struct{ url string }

func (p postman) Send(ctx context.Context, l notify.Letter) error {
	text, err := json.Marshal(l)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(text))
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("the mail server says " + res.Status)
	}
	return nil
}

func (p paper) playBroker() error {
	port, err := portOf(p.Address)
	if err != nil {
		return err
	}
	s, err := server.NewServer(&server.Options{
		Host: "127.0.0.1", Port: port, JetStream: true, StoreDir: p.Folder, NoLog: true, NoSigs: true,
	})
	if err != nil {
		return err
	}
	s.Start()
	s.WaitForShutdown()
	return nil
}

// playDatabase starts PostgreSQL and says which process it is. It ends when PostgreSQL does.
func (p paper) playDatabase() error {
	programs, err := pgtest.Programs()
	if err != nil {
		return err
	}
	port, err := portOf(p.Address)
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(programs, "postgres"), "-D", p.Folder, "-p", strconv.Itoa(port),
		"-c", "listen_addresses=127.0.0.1", "-c", "unix_socket_directories=", "-c", "max_connections=300")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	fmt.Printf("process %d\n", cmd.Process.Pid)
	// At the very end, it may stop properly. A database that is killed leaves a piece of
	// shared memory behind. The next start cleans that up, and there won't be one.
	ended := make(chan error, 1)
	go leaveWithExam(func() {
		_ = cmd.Process.Signal(os.Interrupt)
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
		}
	})
	err = cmd.Wait()
	ended <- err
	return err
}

func portOf(address string) (int, error) {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(port)
}

// A victim is a part that can die at any moment. Somebody starts it again each time, as a
// platform does: after a short pause, and without asking why it ended.
type victim struct {
	name  string
	paper paper
	log   *logbook

	mu     sync.Mutex
	cmd    *exec.Cmd
	pipe   io.Closer // when it closes, the process ends
	said   *logbook  // since the last start
	starts int
	wiped  bool // its files are gone when it starts the next time
}

// restartAfter is how long a dead part stays dead.
const restartAfter = 100 * time.Millisecond

func (v *victim) keepAlive(ctx context.Context) {
	for ctx.Err() == nil {
		cmd, err := v.start()
		if err != nil {
			fmt.Fprintln(v.log, "can't start:", err)
			return
		}
		_ = cmd.Wait()
		select {
		case <-time.After(restartAfter):
		case <-ctx.Done():
		}
	}
}

func (v *victim) start() (*exec.Cmd, error) {
	v.mu.Lock()
	text, err := json.Marshal(v.paper)
	v.mu.Unlock()
	if err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd, said := exec.Command(self), &logbook{}
	cmd.Env = append(os.Environ(), examPaper+"="+string(text))
	cmd.Stdout, cmd.Stderr = said, v.log
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.wiped {
		if err := os.RemoveAll(v.paper.Folder); err != nil {
			return nil, err
		}
		v.wiped = false
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	v.cmd, v.pipe, v.said = cmd, pipe, said
	v.starts++
	return cmd, nil
}

// setClock takes over the clock of p. The part reads it when it starts the next time.
func (v *victim) setClock(p paper) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.paper.Began, v.paper.Slow = p.Began, p.Slow
}

// started counts how often this part was started.
func (v *victim) started() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.starts
}

var processNumber = regexp.MustCompile(`process (\d+)`)

// kill does what "kill -9" does: the process gets no time for anything.
func (v *victim) kill() {
	v.mu.Lock()
	defer v.mu.Unlock()
	target := v.cmd.Process
	if v.paper.Role == "database" {
		m := processNumber.FindStringSubmatch(v.said.String())
		if m == nil {
			_ = target.Kill() // it isn't up yet, and won't be
			return
		}
		pid, _ := strconv.Atoi(m[1])
		var err error
		if target, err = os.FindProcess(pid); err != nil {
			return
		}
	}
	_ = target.Kill()
}

// end lets a part go when the exam is over.
func (v *victim) end() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.pipe != nil {
		_ = v.pipe.Close()
	}
}

// lastWords returns the end of what a part has written.
func (v *victim) lastWords() string {
	lines := strings.Split(strings.TrimSpace(v.log.String()), "\n")
	lines = lines[max(0, len(lines)-6):]
	for i, line := range lines {
		lines[i] = line[:min(len(line), 240)]
	}
	return strings.Join(lines, "\n")
}

// loseDisk kills a part, and all of its files are gone.
func (v *victim) loseDisk() {
	v.mu.Lock()
	v.wiped = true
	v.mu.Unlock()
	v.kill()
}

// freeAddress finds a port that nobody uses.
func freeAddress(t testing.TB) string {
	t.Helper()
	ln := listen(t)
	defer ln.Close()
	return ln.Addr().String()
}

// newDatabase makes the files of an empty PostgreSQL, or skips the test.
func newDatabase(t testing.TB, folder string) {
	t.Helper()
	programs, err := pgtest.Programs()
	if err != nil {
		t.Skipf("the exam kills a PostgreSQL of its own, so it needs the programs on this computer: %v", err)
	}
	cmd := exec.Command(filepath.Join(programs, "initdb"), "--pgdata="+folder, "--username=postgres", "--auth=trust", "--encoding=UTF8", "--locale=C")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("initdb: %v\n%s", err, said)
	}
}
