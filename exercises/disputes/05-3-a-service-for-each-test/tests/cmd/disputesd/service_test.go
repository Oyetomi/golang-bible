package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"meridian/api"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/pgtest"
)

// A service is the whole program for one test. run starts it, as main does, with a
// database, a clock and a log that no other test has. The test talks to it over
// HTTP, with the client that was made from the contract.
type service struct {
	staff, acme, harbour *api.ClientWithResponses // the same service, for three callers

	clock    *clock
	log      *logbook
	database string // its address, for a test that wants to get in the way
}

// A setup is what a test can change before its service starts.
type setup struct {
	settings
	wire http.RoundTripper // carries each request there and each answer back
}

var (
	acmeToken, acmeEntry       = httpapi.NewToken("M-4") // Acme Coffee
	harbourToken, harbourEntry = httpapi.NewToken("M-9") // another merchant
)

// startService starts a service on Monday 1 March 2027 at 09:00. It stops when the
// test ends.
func startService(t testing.TB, changes ...func(*setup)) *service {
	t.Helper()
	known, err := httpapi.ParseTokens(staffEntry + "," + acmeEntry + "," + harbourEntry)
	if err != nil {
		t.Fatal(err)
	}
	s := &service{
		clock:    &clock{at: time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)},
		log:      &logbook{},
		database: pgtest.URL(t),
	}
	with := setup{
		settings: settings{databaseURL: s.database, tokens: known, now: s.clock.now, log: slog.New(slog.NewTextHandler(s.log, nil))},
		wire:     &http.Transport{},
	}
	for _, change := range changes {
		change(&with)
	}

	ln := listen(t)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := run(ctx, ln, with.settings); err != nil {
			t.Errorf("run returned the error %v", err)
		}
		ln.Close() // or a client would wait for an answer that never comes
	}()
	t.Cleanup(func() {
		stop()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Error("20 seconds after the stop signal, run had not returned")
		}
	})

	url := "http://" + ln.Addr().String()
	s.staff, s.acme, s.harbour = caller(t, url, staffToken, with.wire), caller(t, url, acmeToken, with.wire), caller(t, url, harbourToken, with.wire)
	return s
}

// caller returns a client that shows this token.
func caller(t testing.TB, url, token string, wire http.RoundTripper) *api.ClientWithResponses {
	t.Helper()
	c, err := api.NewClientWithResponses(url,
		api.WithHTTPClient(&http.Client{Transport: wire, Timeout: 10 * time.Second}),
		api.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
			r.Header.Set("Authorization", "Bearer "+token)
			return nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// open opens a dispute about Acme's payment P-88.
func (s *service) open(t testing.TB) *api.Dispute {
	t.Helper()
	got, err := s.staff.OpenDisputeWithResponse(t.Context(), api.NewDispute{
		MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
	})
	if err != nil {
		t.Fatalf("opening a dispute: %v", err)
	}
	if got.JSON201 == nil {
		t.Fatalf("opening a dispute: %s; want 201 and the dispute", said(got))
	}
	return got.JSON201
}

// read returns a dispute as it is now.
func (s *service) read(t testing.TB, id string) *api.Dispute {
	t.Helper()
	got, err := s.staff.GetDisputeWithResponse(t.Context(), id)
	if err != nil {
		t.Fatalf("reading %s: %v", id, err)
	}
	if got.JSON200 == nil {
		t.Fatalf("reading %s: %s; want 200 and the dispute", id, said(got))
	}
	return got.JSON200
}

// An answer is what all answers of the client have in common.
type answer interface {
	StatusCode() int
	GetBody() []byte
}

// said writes an answer the way that a failure message needs it.
func said(got answer) string {
	body := strings.TrimSpace(string(got.GetBody()))
	if body == "" {
		body = "an empty body"
	}
	return fmt.Sprintf("the answer was %d with %s", got.StatusCode(), body)
}

// A clock shows the time that the test has set. It's read by the service while the
// test sets it, so it needs a lock.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = at
}
