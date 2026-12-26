package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/pgtest"
)

func TestDatabase(t *testing.T) {
	t.Run("with a database, a dispute is still there after a restart", func(t *testing.T) {
		t.Parallel()
		address := pgtest.URL(t)
		first := launch(t, address)
		if status, body := first.call("POST", "/disputes", newDispute); status != 201 {
			t.Fatalf("POST /disputes answered %d %s; want 201", status, body)
		}
		first.stop(t)
		second := launch(t, address)
		if status, body := second.call("GET", "/disputes/D-1", ""); status != 200 || !strings.Contains(body, `"P-88"`) {
			t.Errorf("after a restart, GET /disputes/D-1 answered %d %s; want 200 and the dispute of payment P-88", status, body)
		}
	})
	t.Run("without a database, the program works in memory", func(t *testing.T) {
		t.Parallel()
		p := launch(t, "")
		p.call("POST", "/disputes", newDispute)
		if status, body := p.call("GET", "/disputes/D-1", ""); status != 200 {
			t.Errorf("GET /disputes/D-1 answered %d %s; want 200", status, body)
		}
		if status, body := p.call("GET", "/readyz", ""); status != 200 {
			t.Errorf("GET /readyz answered %d %s; want 200, because memory is always there", status, body)
		}
	})
	t.Run("the log says where disputes are kept, and never the password", func(t *testing.T) {
		t.Parallel()
		address := pgtest.URL(t)
		if said := launch(t, "").log.String(); !strings.Contains(said, "memory") {
			t.Errorf("without a database, the log says\n%swant a line with the word memory", said)
		}
		said := launch(t, address).log.String()
		if !strings.Contains(said, "Postgres") || strings.Contains(said, "memory") {
			t.Errorf("with a database, the log says\n%swant a line with the word Postgres, and none about memory", said)
		}
		if u, _ := url.Parse(address); u != nil {
			if secret, _ := u.User.Password(); secret != "" && strings.Contains(said, secret) {
				t.Error("the log holds the password of the database")
			}
		}
	})
	t.Run("when the database can't be reached at the start, run returns an error", func(t *testing.T) {
		t.Parallel()
		ln := listen(t)
		done := make(chan error, 1)
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		go func() {
			done <- run(ctx, ln, settings{
				databaseURL: "postgres://ana@127.0.0.1:1/disputes?sslmode=disable", tokens: tokens(), now: time.Now, log: slog.New(slog.DiscardHandler),
			})
		}()
		time.AfterFunc(2*time.Second, cancel)
		if err := <-done; err == nil {
			t.Error("nobody listens at the database's address, and run went on; it must return the error. A program that quietly keeps disputes in memory looks as if all is well")
		}
	})
	t.Run("a request that was running at the stop signal is still saved", func(t *testing.T) {
		t.Parallel()
		address := pgtest.URL(t)
		p := launch(t, address)
		conn, err := net.Dial("tcp", p.addr)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		middle := len(newDispute) / 2
		fmt.Fprintf(conn, "POST /disputes HTTP/1.1\r\nHost: disputes\r\nAuthorization: Bearer %s\r\nExpect: 100-continue\r\nContent-Length: %d\r\n\r\n", staffToken, len(newDispute))
		answers := bufio.NewReader(conn)
		if res, err := http.ReadResponse(answers, nil); err != nil || res.StatusCode != 100 { // the handler reads the body now
			t.Fatalf("the server didn't ask for the body: %v", err)
		}
		_, _ = io.WriteString(conn, newDispute[:middle])
		p.cancel()
		p.waitUntilClosed(t)
		_, _ = io.WriteString(conn, newDispute[middle:])
		res, err := http.ReadResponse(answers, nil)
		if err != nil || res.StatusCode != 201 {
			t.Errorf("the request was running when the stop signal came. Its answer: %v, error %v; want 201", res, err)
		}
		p.stop(t)
		if status, _ := launch(t, address).call("GET", "/disputes/D-1", ""); status != 200 {
			t.Errorf("after the next start, GET /disputes/D-1 answered %d; want 200", status)
		}
	})
	t.Run("GET /readyz answers 503 while the database can't be reached, and 200 when it's back", func(t *testing.T) {
		t.Parallel()
		address, wire := through(t, pgtest.URL(t))
		p := launch(t, address)
		ask := func(when string, want int) {
			t.Helper()
			var status int
			for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
				if status, _ = p.call("GET", "/readyz", ""); status == want {
					break
				}
			}
			if status != want {
				t.Errorf("%s, GET /readyz answers %d; want %d", when, status, want)
			}
			if alive, _ := p.call("GET", "/healthz", ""); alive != 200 {
				t.Errorf("%s, GET /healthz answers %d; want 200, because the program itself is fine", when, alive)
			}
		}
		ask("with its database", 200)
		wire.cut()
		ask("with the wire to its database cut", 503)
		wire.mend()
		ask("with the wire mended", 200)
	})
	t.Run("when the database hangs, GET /readyz answers 503 within 5 seconds", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) { // the clock jumps, so this takes no time
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			h := ready(func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			}, slog.New(slog.DiscardHandler))
			before, res := time.Now(), httptest.NewRecorder()
			h(res, httptest.NewRequestWithContext(ctx, "GET", "/readyz", nil))
			if took := time.Since(before); res.Code != 503 || took > 5*time.Second {
				t.Errorf("GET /readyz answered %d after %v; want 503 within 5 seconds", res.Code, took)
			}
		})
	})
}

// A real is one call of run with a real network and, mostly, a real database.
type real struct {
	addr   string
	cancel context.CancelFunc // the stop signal
	done   chan error
	log    *logbook
}

func listen(t testing.TB) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

// launch starts run and returns when it answers.
func launch(t *testing.T, databaseURL string) *real {
	t.Helper()
	ln := listen(t)
	ctx, cancel := context.WithCancel(t.Context())
	p := &real{addr: ln.Addr().String(), cancel: cancel, done: make(chan error, 1), log: &logbook{}}
	go func() {
		p.done <- run(ctx, ln, settings{databaseURL: databaseURL, tokens: tokens(), now: time.Now, log: slog.New(slog.NewTextHandler(p.log, nil))})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-p.done:
		case <-time.After(20 * time.Second):
			t.Error("20 seconds after the stop signal, run had not returned")
		}
	})
	if status, answer := p.call("GET", "/healthz", ""); status != 200 {
		select {
		case err := <-p.done:
			p.done <- err
			t.Fatalf("run returned at once, with the error %v", err)
		default:
			t.Fatalf("GET /healthz answered %d %s; want 200", status, answer)
		}
	}
	return p
}

// stop sends the stop signal and waits until run has returned.
func (p *real) stop(t *testing.T) {
	t.Helper()
	p.cancel()
	select {
	case err := <-p.done:
		if err != nil {
			t.Errorf("after the stop signal, run returned the error %v; want none", err)
		}
		p.done <- err // for the cleanup
	case <-time.After(20 * time.Second):
		t.Fatal("20 seconds after the stop signal, run had not returned")
	}
}

// waitUntilClosed returns when nobody new can connect: Shutdown has begun.
func (p *real) waitUntilClosed(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		conn, err := net.Dial("tcp", p.addr)
		if err != nil {
			return
		}
		conn.Close()
	}
	t.Fatal("5 seconds after the stop signal, the program still takes new connections")
}

func (p *real) call(method, path, body string) (status int, answer string) {
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 10 * time.Second}
	req, err := http.NewRequest(method, "http://"+p.addr+path, strings.NewReader(body))
	if err != nil {
		return 0, err.Error()
	}
	req.Header.Set("Authorization", "Bearer "+staffToken)
	res, err := client.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res.StatusCode, strings.TrimSpace(string(data))
}

// A logbook keeps what the program logs.
type logbook struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *logbook) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *logbook) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

// A wire stands between the program and its database, so that a test can cut it.
type wire struct {
	to string

	mu    sync.Mutex
	isCut bool
	conns []net.Conn
}

// through returns an address that reaches the same database by way of a wire.
func through(t *testing.T, database string) (address string, w *wire) {
	t.Helper()
	u, err := url.Parse(database)
	if err != nil {
		t.Fatal(err)
	}
	ln := listen(t)
	w = &wire{to: u.Host}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			w.join(conn)
		}
	}()
	t.Cleanup(w.cut)
	u.Host = ln.Addr().String()
	return u.String(), w
}

func (w *wire) join(near net.Conn) {
	w.mu.Lock()
	defer w.mu.Unlock()
	far, err := net.Dial("tcp", w.to)
	if w.isCut || err != nil {
		near.Close()
		if err == nil {
			far.Close()
		}
		return
	}
	w.conns = append(w.conns, near, far)
	go pipe(near, far)
	go pipe(far, near)
}

func pipe(to, from net.Conn) {
	_, _ = io.Copy(to, from)
	to.Close()
}

func (w *wire) cut() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.isCut = true
	for _, conn := range w.conns {
		conn.Close()
	}
	w.conns = nil
}

func (w *wire) mend() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.isCut = false
}
