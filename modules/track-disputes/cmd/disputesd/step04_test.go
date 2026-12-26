package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/disputes/httpapi"
)

const newDispute = `{"merchant_id": "M-4", "payment_id": "P-88", "amount_cents": 4250, "currency": "USD", "reason": "goods_not_received"}`

// Since chapter 4 the program wants to know who is calling. In these tests that's
// always Meridian's staff.
var staffToken, staffEntry = httpapi.NewToken("staff")

func tokens() httpapi.Tokens {
	all, err := httpapi.ParseTokens(staffEntry)
	if err != nil {
		panic(err)
	}
	return all
}

func TestRun(t *testing.T) {
	t.Run("the program answers, and remembers a dispute while it runs", func(t *testing.T) {
		start(t, func(p *program) {
			if status, body := p.call("POST", "/disputes", newDispute); status != 201 {
				t.Errorf("POST /disputes answered %d %s; want 201", status, body)
			}
			if status, body := p.call("GET", "/disputes/D-1", ""); status != 200 || !strings.Contains(body, `"P-88"`) {
				t.Errorf("GET /disputes/D-1 answered %d %s; want 200 and the dispute of payment P-88", status, body)
			}
		})
	})
	t.Run("with nothing running, it stops at once and returns no error", func(t *testing.T) {
		start(t, func(p *program) {
			p.signal()
			before := time.Now()
			err, returned := p.wait()
			switch took := time.Since(before); {
			case !returned:
				t.Error("a minute after the stop signal, run had not returned")
			case err != nil:
				t.Errorf("run returned the error %q; want nil, because the stop went as planned", err)
			case took > time.Second:
				t.Errorf("run took %v to stop with no request running; want less than a second", took)
			}
		})
	})
	t.Run("after the stop signal, nobody new can connect", func(t *testing.T) {
		start(t, func(p *program) {
			ana := p.halfRequest()
			defer ana.Close()
			p.signal()
			if status, _ := p.call("GET", "/healthz", ""); status != 0 {
				t.Errorf("Ben came after the stop signal and GET /healthz answered him %d; want no connection", status)
			}
		})
	})
	t.Run("a request that was already running gets its answer before the program ends", func(t *testing.T) {
		start(t, func(p *program) {
			ana := p.halfRequest()
			defer ana.Close()
			p.signal()
			if err, returned := p.returned(); returned {
				t.Errorf("run returned (its error: %v) while Ana's request was still running; main would end now, and her answer would be lost", err)
				return
			}
			if status := ana.finish(); status != 201 {
				t.Errorf("Ana sent the rest of her request after the stop signal and got the status %d; want 201 (0 means no answer)", status)
			}
			switch err, returned := p.wait(); {
			case !returned:
				t.Error("Ana has her answer, and a minute later run had not returned")
			case err != nil:
				t.Errorf("Ana has her answer, and run returned the error %q; want nil, because the stop went as planned", err)
			}
		})
	})
	t.Run("a client that stalls can't keep the program alive", func(t *testing.T) {
		start(t, func(p *program) {
			ana := p.halfRequest()
			defer ana.Close()
			p.signal()
			if _, returned := p.wait(); !returned {
				t.Error("a client stopped halfway through its request, and a minute after the stop signal run was still waiting for it")
			}
		})
	})
	t.Run("when the server can't run, run says why and waits for no signal", func(t *testing.T) {
		start(t, func(p *program) {
			p.net.Close()
			switch err, returned := p.wait(); {
			case !returned:
				t.Error("the listener was closed, and a minute later run was still going; the program would look alive and answer nobody")
			case err == nil:
				t.Error("the listener was closed and run returned nil; want the server's error")
			}
		})
	})
}

// A program is one call of run. Its clock belongs to the test: when everybody is
// waiting, it jumps to the next thing that will happen, so a minute costs nothing.
type program struct {
	net    *memNet
	signal func() // the stop signal
	done   chan error
}

// start calls run on a network inside the test, then f, and cleans up.
func start(t *testing.T, f func(p *program)) {
	t.Helper()
	defer func() {
		switch p := recover(); {
		case p == nil:
		case strings.Contains(fmt.Sprint(p), "deadlock"):
			t.Error("run is stuck: every goroutine is waiting for another one, and closing the listener doesn't end it")
		default:
			panic(p)
		}
	}()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		p := &program{net: newMemNet(), done: make(chan error, 1)}
		p.signal = func() {
			cancel()
			synctest.Wait() // until run has done all it can do for now
		}
		go func() {
			p.done <- run(ctx, p.net, settings{tokens: tokens(), now: inMarch, log: slog.New(slog.DiscardHandler)})
		}()
		synctest.Wait()
		f(p)
		cancel()
		p.net.Close()           // ends a server that nobody stopped
		time.Sleep(time.Minute) // a closing connection lingers for half a second
	})
}

// inMarch is the clock of these disputes. The clock of synctest starts in the year 2000,
// and the card network's rules that we have don't go back that far.
func inMarch() time.Time { return time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC) }

// returned says whether run has returned by now.
func (p *program) returned() (error, bool) {
	select {
	case err := <-p.done:
		return err, true
	default:
		return nil, false
	}
}

// wait gives run a minute to return.
func (p *program) wait() (error, bool) {
	select {
	case err := <-p.done:
		return err, true
	case <-time.After(time.Minute):
		return nil, false
	}
}

// call sends one request. The status is 0 when there was no answer.
func (p *program) call(method, path, body string) (status int, answer string) {
	client := http.Client{
		Transport: &http.Transport{DialContext: p.net.dial, DisableKeepAlives: true},
		Timeout:   time.Minute,
	}
	req, err := http.NewRequest(method, "http://disputes"+path, strings.NewReader(body))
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

// A half is a request of which only the first part has been sent.
type half struct {
	net.Conn
	rest   string
	status chan int // of the answer; 0 when the connection broke
}

// halfRequest starts to open a dispute and stops in the middle of the body. The
// handler is now running and waits for the rest.
func (p *program) halfRequest() *half {
	conn, err := p.net.dial(context.Background(), "", "")
	if err != nil {
		conn, _ = net.Pipe() // with nobody at the other end
		conn.Close()
	}
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
	middle := len(newDispute) / 2
	h := &half{Conn: conn, rest: newDispute[middle:], status: make(chan int, 1)}
	fmt.Fprintf(conn, "POST /disputes HTTP/1.1\r\nHost: disputes\r\nAuthorization: Bearer %s\r\nContent-Length: %d\r\n\r\n%s", staffToken, len(newDispute), newDispute[:middle])
	go func() {
		res, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			h.status <- 0
			return
		}
		h.status <- res.StatusCode
	}()
	synctest.Wait()
	return h
}

// finish sends the rest and returns the status of the answer.
func (h *half) finish() int {
	_, _ = io.WriteString(h, h.rest) // when this fails there is no answer either
	return <-h.status
}

// A memNet is a network in memory: the listener that run serves, and the way for
// clients to reach it. It needs no port, and the test's clock knows when
// everybody on it is waiting. A real network would hide that.
type memNet struct {
	arriving chan net.Conn
	closed   chan struct{}
	once     sync.Once
}

func newMemNet() *memNet {
	return &memNet{arriving: make(chan net.Conn), closed: make(chan struct{})}
}

func (n *memNet) Accept() (net.Conn, error) {
	select {
	case conn := <-n.arriving:
		return conn, nil
	case <-n.closed:
		return nil, net.ErrClosed
	}
}

func (n *memNet) Close() error {
	n.once.Do(func() { close(n.closed) })
	return nil
}

func (n *memNet) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080} }

func (n *memNet) dial(context.Context, string, string) (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case n.arriving <- server:
		return client, nil
	case <-n.closed:
		return nil, errors.New("connection refused")
	case <-time.After(time.Minute):
		return nil, errors.New("nobody accepted the connection")
	}
}
