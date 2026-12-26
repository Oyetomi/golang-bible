package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"meridian/api"
)

// This file tests a test. It runs checkLateEvidence against the real service, and
// then against five services that are broken, each in its own way. A test that
// passes for one of those can't notice that mistake.

// A fault breaks a service from outside: its clock, or what goes over the wire.
type fault struct {
	service string // what is wrong with it
	apply   func(*setup)
}

var faults = []fault{
	{"answers 500 when evidence comes too late", overWire(func(r *http.Request, send http.RoundTripper) (*http.Response, error) {
		res, err := send.RoundTrip(r)
		if err == nil && isEvidence(r) && res.StatusCode == 409 {
			res.Body.Close()
			return instead(r, 500, `{"code":"internal","message":"something went wrong on our side"}`), nil
		}
		return res, err
	})},
	{"still takes evidence at the due moment itself", func(with *setup) {
		clock := with.now
		with.now = func() time.Time { return clock().Add(-time.Microsecond) }
	}},
	{"refuses late evidence as already_sent", overWire(func(r *http.Request, send http.RoundTripper) (*http.Response, error) {
		res, err := send.RoundTrip(r)
		if err == nil && isEvidence(r) && res.StatusCode == 409 {
			res.Body.Close()
			return instead(r, 409, `{"code":"already_sent","message":"evidence was already sent for this dispute"}`), nil
		}
		return res, err
	})},
	{"refuses all evidence as too late, also when it comes in time", overWire(func(r *http.Request, send http.RoundTripper) (*http.Response, error) {
		if isEvidence(r) {
			return instead(r, 409, `{"code":"too_late","message":"the time to send evidence is over"}`), nil
		}
		return send.RoundTrip(r)
	})},
	{"refuses late evidence, and keeps it anyway", func(with *setup) {
		var mu sync.Mutex
		kept := map[string]string{} // by dispute, what was refused
		overWire(func(r *http.Request, send http.RoundTripper) (*http.Response, error) {
			var sent api.Evidence
			if isEvidence(r) {
				body, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(body, &sent)
				r.Body = io.NopCloser(bytes.NewReader(body))
			}
			res, err := send.RoundTrip(r)
			if err != nil {
				return nil, err
			}
			mu.Lock()
			defer mu.Unlock()
			if isEvidence(r) && res.StatusCode == 409 {
				kept[path.Base(path.Dir(r.URL.Path))] = sent.Text
			}
			text, wasRefused := kept[path.Base(r.URL.Path)]
			var d api.Dispute
			if r.Method != "GET" || !wasRefused || json.NewDecoder(res.Body).Decode(&d) != nil {
				return res, nil
			}
			res.Body.Close()
			d.Status, d.Evidence, d.Version = "evidence_sent", &text, d.Version+1
			changed, _ := json.Marshal(d)
			return instead(r, 200, string(changed)), nil
		})(with)
	}},
}

func TestYourTest(t *testing.T) {
	t.Run("your test passes when nothing is broken", func(t *testing.T) {
		t.Parallel()
		for _, text := range complaints(t, startService(t)) {
			t.Errorf("your test complained about a service that is right: %s", text)
		}
	})
	for _, f := range faults {
		t.Run("your test notices a service that "+f.service, func(t *testing.T) {
			t.Parallel()
			if len(complaints(t, startService(t, f.apply))) == 0 {
				t.Errorf("your test let it through: it passed for a service that %s", f.service)
			}
		})
	}
	t.Run("when your test fails, it says what the service answered", func(t *testing.T) {
		t.Parallel()
		said := strings.Join(complaints(t, startService(t, faults[0].apply)), "\n")
		if !strings.Contains(said, "500") {
			t.Errorf("the service answered 500. This is all that your test said: %q; want the 500 in it, or the next person has to go and look", said)
		}
	})
}

// complaints runs your test against s and returns everything that it complained
// about. Nothing means that your test passed.
func complaints(t *testing.T, s *service) []string {
	w := &witness{TB: t}
	done := make(chan struct{})
	go func() { // Fatal ends the goroutine of its test, so the test gets one of its own
		defer close(done)
		defer func() {
			if p := recover(); p != nil {
				w.complain(fmt.Sprintf("panic: %v", p))
			}
		}()
		checkLateEvidence(w, s)
	}()
	<-done
	return w.said
}

// A witness stands in for a *testing.T. It writes down each complaint, and lets no
// other test fail for it.
type witness struct {
	testing.TB // the real one, for everything that isn't a complaint
	mu         sync.Mutex
	said       []string
}

func (w *witness) complain(text string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.said = append(w.said, strings.TrimSpace(text))
}

func (w *witness) Failed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.said) > 0
}

func (w *witness) Helper()                           {}
func (w *witness) Log(...any)                        {}
func (w *witness) Logf(string, ...any)               {}
func (w *witness) Error(args ...any)                 { w.complain(fmt.Sprintln(args...)) }
func (w *witness) Errorf(format string, args ...any) { w.complain(fmt.Sprintf(format, args...)) }
func (w *witness) Fail()                             { w.complain("your test failed without a word") }
func (w *witness) FailNow()                          { w.Fail(); runtime.Goexit() }
func (w *witness) Fatal(args ...any)                 { w.Error(args...); runtime.Goexit() }
func (w *witness) Fatalf(format string, args ...any) { w.Errorf(format, args...); runtime.Goexit() }
func (w *witness) SkipNow()                          { runtime.Goexit() }
func (w *witness) Skip(...any)                       { runtime.Goexit() }
func (w *witness) Skipf(string, ...any)              { runtime.Goexit() }

func isEvidence(r *http.Request) bool {
	return r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/evidence")
}

// overWire lets carry decide about each request and each answer.
func overWire(carry func(r *http.Request, send http.RoundTripper) (*http.Response, error)) func(*setup) {
	return func(with *setup) {
		send := with.wire
		with.wire = roundTrip(func(r *http.Request) (*http.Response, error) { return carry(r, send) })
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// instead makes an answer that doesn't come from the service.
func instead(r *http.Request, status int, body string) *http.Response {
	res := httptest.NewRecorder()
	res.Header().Set("Content-Type", "application/json")
	res.WriteHeader(status)
	res.WriteString(body)
	answer := res.Result()
	answer.Request = r
	return answer
}
