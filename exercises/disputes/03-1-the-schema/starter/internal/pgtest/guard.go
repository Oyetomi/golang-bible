package pgtest

import (
	"bufio"
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
)

// A test can end without running any more of its own code: a time limit, Ctrl-C,
// kill -9. So the test doesn't start the server itself. A second process does, the
// guard. It reads from a pipe that only the test's process can write to. Nobody
// ever writes. But when the test's process ends, for whatever reason, the operating
// system closes the pipe, and then the guard takes the server away.

// guardRun is set in the guard's environment. Its value names the test run.
const guardRun = "PGTEST_GUARD_RUN"

// The guard is the same program as the test, started once more. An init function
// runs before main, so the guard never gets as far as running tests.
func init() {
	if run := os.Getenv(guardRun); run != "" {
		guard(run)
		os.Exit(0)
	}
}

func guard(run string) {
	// Ctrl-C reaches the guard as well, and it still has work to do. Asking to be
	// told about signals keeps them from ending it.
	signal.Notify(make(chan os.Signal, 1))
	address, stop, err := start(run)
	if err != nil {
		fmt.Println("error", strings.ReplaceAll(err.Error(), "\n", " "))
		return
	}
	fmt.Println("ready", address)
	_, _ = io.Copy(io.Discard, os.Stdin) // returns when the test's process has ended
	stop()
}

// theServer returns this process's server. The first call starts a guard.
var theServer = sync.OnceValues(func() (server, error) {
	self, err := os.Executable()
	if err != nil {
		return server{}, err
	}
	run := strings.ToLower(rand.Text()[:10])
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), guardRun+"="+run)
	if guardPipe, err = cmd.StdinPipe(); err != nil {
		return server{}, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return server{}, err
	}
	if err := cmd.Start(); err != nil {
		return server{}, err
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	word, text, _ := strings.Cut(strings.TrimSpace(line), " ")
	if word != "ready" {
		return server{}, errors.New(cmp.Or(text, "the guard ended without a word"))
	}
	return newServer(text, run)
})

// guardPipe is the test's end of the pipe. It has to stay reachable, because Go
// closes a file that nothing refers to any more.
var guardPipe io.Closer

// start finds a server or starts one. It runs in the guard.
func start(run string) (address string, stop func(), err error) {
	sweep()
	if yours := os.Getenv("DISPUTES_TEST_DATABASE_URL"); yours != "" {
		s, err := newServer(yours, run)
		if err != nil {
			return "", nil, fmt.Errorf("DISPUTES_TEST_DATABASE_URL: %w", err)
		}
		// All that is ours on your server is what a killed test left behind.
		return yours, func() { _ = s.dropAll() }, nil
	}
	programs, notLocal := Programs()
	if notLocal == nil {
		return startLocal(programs)
	}
	address, stop, notDocker := startDocker("pgtest-" + run)
	if notDocker == nil {
		return address, stop, nil
	}
	return "", nil, fmt.Errorf("these tests need PostgreSQL 15 or later: install it from https://www.postgresql.org/download/ (it doesn't have to run), start Docker, or set DISPUTES_TEST_DATABASE_URL (%w; %w)", notLocal, notDocker)
}
