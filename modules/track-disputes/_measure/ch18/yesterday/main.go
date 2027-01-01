// Yesterday opens disputes with the real program, lets merchants answer half of them, and
// then delivers all the news about the opening a second time, as if somebody had sent back
// yesterday's letters. How many merchants are asked for evidence that they have sent?
//
//	go run ./measure/yesterday <disputesd after chapter 17> <disputesd after chapter 18>
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/disputes/httpapi"
	"meridian/internal/messaging"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

const disputes = 200

var check = brokerd.Check

func main() {
	brokerd.Main()
	flag.Parse()
	pg, err := pgserver.New()
	check(err)
	defer pg.Close()
	fmt.Printf("%d disputes, and %d of them are answered. Then all the news comes a second time.\n\n", disputes, disputes/2)
	fmt.Printf("%-18s %12s %12s %16s %8s\n", "", "still open", "answered", "for one letter", "lines")
	for i, name := range []string{"after chapter 17", "after chapter 18"} {
		try(name, flag.Arg(i), pg)
	}
	fmt.Print("\nstill open:     letters that came again, to merchants who still have to answer\nanswered:       letters that asked for evidence which was there already\n",
		"for one letter: the listener's time, median\nlines:          of the 8 lines in the broker, those in which our messages stood\n")
}

var letter = regexp.MustCompile(`Dispute (D-\d+): answer`)

// A post counts the letters in the program's log, and how long the listener took for each message.
type post struct {
	mu      sync.Mutex
	letters map[string]int
	took    []time.Duration
}

func (p *post) read(line string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m := letter.FindStringSubmatch(line); m != nil {
		p.letters[m[1]]++
	}
	if _, after, ok := strings.Cut(line, " took="); ok && strings.Contains(line, "message handled") && strings.Contains(line, "dispute_opened") {
		if d, err := time.ParseDuration(strings.Fields(after)[0]); err == nil {
			p.took = append(p.took, d)
		}
	}
}

// until waits until the listener has handled n messages.
func (p *post) until(n int) {
	for late := time.Now().Add(time.Minute); ; time.Sleep(20 * time.Millisecond) {
		p.mu.Lock()
		done := len(p.took)
		p.mu.Unlock()
		if done >= n {
			return
		}
		if time.Now().After(late) {
			check(fmt.Errorf("after a minute, %d of %d messages are handled", done, n))
		}
	}
}

func try(name, program string, pg *pgserver.Server) {
	ctx := context.Background()
	database, err := pg.Database("chapter_" + name[len(name)-2:])
	check(err)
	dir, err := os.MkdirTemp("", "yesterday-")
	check(err)
	defer os.RemoveAll(dir)
	broker := brokerd.Start(filepath.Join(dir, "broker"), "")
	defer broker.Kill()
	staff, staffEntry := httpapi.NewToken("staff")
	acme, acmeEntry := httpapi.NewToken("M-4")
	box := &post{letters: map[string]int{}}
	url, _, end := start(program, append(os.Environ(), "DATABASE_URL="+database, "NATS_URL="+broker.URL, "DISPUTES_TOKENS="+staffEntry+","+acmeEntry), box)
	defer end()

	for range disputes {
		call(url+"/disputes", staff, `{"merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received"}`)
	}
	box.until(disputes)
	pool, err := pgxpool.New(ctx, database)
	check(err)
	defer pool.Close()
	rows, err := pool.Query(ctx, `SELECT about, subject, happened_at, correlation_id, data FROM outbox ORDER BY position`)
	check(err)
	news, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (m messaging.Message, err error) {
		err = row.Scan(&m.About, &m.Subject, &m.Time, &m.CorrelationID, &m.Data)
		m.ID = uuid.New().String() // a letter that comes back has a new one, too
		return m, err
	})
	check(err)
	for _, m := range news[:disputes/2] {
		call(url+"/disputes/"+m.About+"/evidence", acme, `{"text":"courier record"}`)
	}

	again, err := messaging.Connect(ctx, broker.URL, messaging.Options{})
	check(err)
	defer again.Close()
	used := lines(ctx, broker.URL)
	for _, m := range news {
		m.About = "" // no line, because the program after chapter 17 doesn't know them yet
		check(again.Publish(ctx, m))
	}
	box.until(2 * disputes)
	open, answered := 0, 0
	for i, m := range news {
		if extra := box.letters[m.About] - 1; i < disputes/2 {
			answered += extra
		} else {
			open += extra
		}
	}
	slices.Sort(box.took)
	fmt.Printf("%-18s %12d %12d %13.1f ms %8d\n", name, open, answered, float64(box.took[len(box.took)/2].Microseconds())/1000, used)
}

// lines counts the lines in which the messages in the broker stand.
func lines(ctx context.Context, url string) int {
	nc, err := nats.Connect(url)
	check(err)
	defer nc.Close()
	js, err := jetstream.New(nc)
	check(err)
	stream, err := js.Stream(ctx, "EVENTS")
	check(err)
	info, err := stream.Info(ctx, jetstream.WithSubjectFilter("event.>"))
	check(err)
	seen := map[string]bool{}
	for subject := range info.State.Subjects {
		if words := strings.Split(subject, "."); len(words) == 4 {
			seen[words[3]] = true
		}
	}
	return len(seen)
}

func call(url, token, body string) {
	r, err := http.NewRequest("POST", url, strings.NewReader(body))
	check(err)
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	answer, err := http.DefaultClient.Do(r)
	check(err)
	defer answer.Body.Close()
	if answer.StatusCode >= 300 {
		check(fmt.Errorf("POST %s: %s", url, answer.Status))
	}
}

// start starts the program and waits until it takes requests. End kills it, unless it's
// dead already, and reads what is left of its log.
func start(program string, env []string, box *post) (url string, cmd *exec.Cmd, end func()) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	check(err)
	address := ln.Addr().String()
	ln.Close()
	cmd = exec.Command(program)
	cmd.Env = append(env[:len(env):len(env)], "ADDR="+address)
	log, err := cmd.StderrPipe()
	check(err)
	check(cmd.Start())
	ready, read := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(read)
		lines, up := bufio.NewScanner(log), false
		for lines.Scan() {
			if !up && strings.Contains(lines.Text(), "disputes are on") {
				up = true
				close(ready)
			}
			box.read(lines.Text())
		}
	}()
	select {
	case <-ready:
	case <-time.After(time.Minute):
		check(fmt.Errorf("%s isn't ready after a minute", program))
	}
	return "http://" + address, cmd, func() {
		_ = cmd.Process.Kill()
		<-read
		_ = cmd.Wait()
	}
}
