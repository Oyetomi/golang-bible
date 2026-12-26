package pgtest

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

// oldest is the first version of PostgreSQL that this book's SQL is meant for.
const oldest = 15

// places are the folders where PostgreSQL's programs usually are. PATH often has
// an old version, or only psql.
var places = []string{
	"/opt/homebrew/opt/postgresql@*/bin",              // Homebrew
	"/usr/local/opt/postgresql@*/bin",                 // Homebrew on a Mac with an Intel chip
	"/home/linuxbrew/.linuxbrew/opt/postgresql@*/bin", // Homebrew on Linux
	"/usr/lib/postgresql/*/bin",                       // Debian and Ubuntu
	"/usr/pgsql-*/bin",                                // Fedora and Red Hat, packages from postgresql.org
	"/Applications/Postgres.app/Contents/Versions/*/bin",
	"/Library/PostgreSQL/*/bin", // the Mac installer from postgresql.org
	`C:\Program Files\PostgreSQL\*\bin`,
}

// Programs returns the folder with the newest PostgreSQL on this computer. Only a
// program that wants to break a server on purpose needs it.
func Programs() (dir string, err error) {
	var dirs []string
	if path, err := exec.LookPath("postgres"); err == nil {
		dirs = append(dirs, filepath.Dir(path))
	}
	for _, place := range places {
		found, _ := filepath.Glob(place)
		dirs = append(dirs, found...)
	}
	newest := 0
	for _, d := range dirs {
		if v := version(d); v > newest {
			newest, dir = v, d
		}
	}
	switch {
	case newest == 0:
		return "", errors.New("it isn't installed here")
	case newest < oldest:
		return "", fmt.Errorf("the newest one here is %d", newest)
	}
	return dir, nil
}

var versionNumber = regexp.MustCompile(`\(PostgreSQL\) (\d+)`)

// version returns 17 for a folder with PostgreSQL 17.6, and 0 when one of the
// programs that we need isn't in it.
func version(dir string) int {
	for _, name := range []string{"initdb", "pg_ctl"} {
		if _, err := exec.LookPath(filepath.Join(dir, name)); err != nil {
			return 0
		}
	}
	said, _ := call(filepath.Join(dir, "postgres"), "--version")
	m := versionNumber.FindStringSubmatch(said)
	if m == nil {
		return 0
	}
	v, _ := strconv.Atoi(m[1])
	return v
}

// These settings make a server fast and forgetful. It never waits for the disk, so
// a power cut could destroy its data. That's fine here, and nowhere else.
var settings = []string{"max_connections=500", "fsync=off", "synchronous_commit=off", "full_page_writes=off"}

// startLocal makes a new server in a temporary folder and starts it.
func startLocal(programs string) (address string, stop func(), err error) {
	dir, err := os.MkdirTemp("", fmt.Sprintf("pgtest-%d-*", os.Getpid())) // see sweep
	if err != nil {
		return "", nil, err
	}
	defer func() {
		if err != nil {
			removeAll(dir)
		}
	}()
	data, log, secret := filepath.Join(dir, "data"), filepath.Join(dir, "log"), filepath.Join(dir, "password")
	password := rand.Text() // or anyone else on this computer could connect
	if err := os.WriteFile(secret, []byte(password), 0o600); err != nil {
		return "", nil, err
	}
	if _, err := call(filepath.Join(programs, "initdb"), "--pgdata="+data, "--username=postgres", "--pwfile="+secret,
		"--auth=scram-sha-256", "--encoding=UTF8", "--locale=C", "--no-sync"); err != nil {
		return "", nil, err
	}
	pgctl := filepath.Join(programs, "pg_ctl")
	options := "-c listen_addresses=127.0.0.1 -c unix_socket_directories="
	for _, s := range settings {
		options += " -c " + s
	}
	for range 5 { // another program can take the free port before our server does
		var port string
		if port, err = freePort(); err != nil {
			return "", nil, err
		}
		if _, err = call(pgctl, "start", "--wait", "--pgdata="+data, "--log="+log, "--options="+options+" -p "+port); err == nil {
			address = addressOf("127.0.0.1:"+port, password)
			break
		}
	}
	if err != nil {
		why, _ := os.ReadFile(log)
		return "", nil, fmt.Errorf("%w: %s", err, why)
	}
	return address, func() {
		_, _ = call(pgctl, "stop", "--wait", "--pgdata="+data, "--mode=immediate") // nothing in it is worth saving
		removeAll(dir)
	}, nil
}

// startDocker runs the official image. The first time, Docker has to download it.
// That can take longer than a test may run, and then the next run finds it there.
func startDocker(name string) (address string, stop func(), err error) {
	password := rand.Text()
	args := []string{"run", "--detach", "--rm", "--name=" + name, "--publish=127.0.0.1::5432", "--env=POSTGRES_PASSWORD=" + password, "postgres:17"}
	for _, s := range settings {
		args = append(args, "-c", s)
	}
	if _, err := call("docker", args...); err != nil {
		return "", nil, err
	}
	stop = func() { _, _ = call("docker", "rm", "--force", "--volumes", name) }
	said, err := call("docker", "port", name, "5432/tcp") // such as 127.0.0.1:55001
	if err == nil {
		address = addressOf(said, password)
		err = waitFor(address)
	}
	if err != nil {
		stop()
		return "", nil, err
	}
	return address, stop, nil
}

// waitFor returns when a connection works. The image starts its server twice, so
// for a short time nobody answers.
func waitFor(address string) error {
	s, err := newServer(address, "")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		if err := s.exec(ctx, "SELECT 1"); err == nil || ctx.Err() != nil {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func addressOf(host, password string) string {
	u := url.URL{Scheme: "postgres", User: url.UserPassword("postgres", password), Host: host, Path: "/postgres", RawQuery: "sslmode=disable"}
	return u.String()
}

func freePort() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer ln.Close()
	_, port, err := net.SplitHostPort(ln.Addr().String())
	return port, err
}

// call runs a program and returns what it said. That goes through a file, because a
// server that pg_ctl started could keep a pipe open.
func call(program string, args ...string) (said string, err error) {
	f, err := os.CreateTemp("", "pgtest-said-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	cmd := exec.Command(program, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C") // on a Mac, the server needs a locale that it knows
	cmd.Stdout, cmd.Stderr = f, f
	err = cmd.Run()
	text, _ := os.ReadFile(f.Name())
	text = bytes.TrimSpace(text)
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", filepath.Base(program), err, text)
	}
	return string(text), nil
}

var folderName = regexp.MustCompile(`^pgtest-(\d+)-\d+$`)

// sweep removes the folders of guards that were killed themselves. Such a server
// may still run. Once a minute PostgreSQL looks whether its folder is still there,
// and it stops when it isn't.
func sweep() {
	found, _ := filepath.Glob(filepath.Join(os.TempDir(), "pgtest-*"))
	for _, dir := range found {
		if m := folderName.FindStringSubmatch(filepath.Base(dir)); m != nil {
			if guard, err := strconv.Atoi(m[1]); err == nil && !alive(guard) {
				removeAll(dir)
			}
		}
	}
}

// alive reports whether there is a process with this id. Signal 0 sends nothing; it
// only asks whether there's somebody to send to.
func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	return err == nil && !errors.Is(p.Signal(syscall.Signal(0)), os.ErrProcessDone)
}

// removeAll tries for a while. A server needs a moment to end, and until then
// Windows can't remove its files.
func removeAll(dir string) {
	for range 50 {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
