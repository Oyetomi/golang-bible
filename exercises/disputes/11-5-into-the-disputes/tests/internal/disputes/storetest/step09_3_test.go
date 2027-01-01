package storetest_test

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/disputes/storetest"
)

// This file tests a test. It runs Crowd with a store that is right, and then with five
// stores that are broken, each in its own way. A test that passes for one of those
// can't notice that mistake.

var broken = []struct {
	store  string // what is wrong with it
	update func(s *brokenStore, change func(*disputes.Dispute) error) error
}{
	{"looks at the credits first, and writes a moment later without looking again", func(s *brokenStore, change func(*disputes.Dispute) error) error {
		before, after, err := s.decide(change)
		if err != nil {
			return err
		}
		time.Sleep(time.Second) // the others look now too
		s.mu.Lock()
		defer s.mu.Unlock()
		s.row.EarlyCredits = append(s.row.EarlyCredits, after.EarlyCredits[len(before.EarlyCredits):]...)
		return nil
	}},
	{"writes the dispute back over what others have given in the meantime", func(s *brokenStore, change func(*disputes.Dispute) error) error {
		_, after, err := s.decide(change)
		if err != nil {
			return err
		}
		time.Sleep(time.Second)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.row = after
		return nil
	}},
	{"refuses every credit after the first, although there is room", inTurn(func(before, after disputes.Stored) (disputes.Stored, error) {
		if len(before.EarlyCredits) > 0 {
			return before, disputes.ErrTooMuch
		}
		return after, nil
	})},
	{"tells one person no, and has kept that credit", inTurn(func(_, after disputes.Stored) (disputes.Stored, error) {
		if len(after.EarlyCredits) == 3 {
			return after, disputes.ErrTooMuch
		}
		return after, nil
	})},
	{"keeps one of the credits under a wrong number", inTurn(func(_, after disputes.Stored) (disputes.Stored, error) {
		if len(after.EarlyCredits) == 3 {
			after.EarlyCredits[2].ID = "F-13"
		}
		return after, nil
	})},
}

func TestYourCrowd(t *testing.T) {
	t.Run("your test passes for a store that is right", func(t *testing.T) {
		for _, text := range complaints(t, memstore.New()) {
			t.Errorf("your test complained about memstore, which is right: %s", text)
		}
	})
	for _, b := range broken {
		t.Run("your test notices a store that "+b.store, func(t *testing.T) {
			if len(complaints(t, &brokenStore{update: b.update})) == 0 {
				t.Errorf("your test let it through: it passed for a store that %s", b.store)
			}
		})
	}
}

// A brokenStore keeps the newest dispute in memory. Its Add and its Get are right.
type brokenStore struct {
	mu     sync.Mutex // guards row
	row    disputes.Stored
	update func(s *brokenStore, change func(*disputes.Dispute) error) error
}

func (s *brokenStore) Add(_ context.Context, d disputes.Dispute) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.row = d.Stored()
	s.row.ID, s.row.Version = "D-1", 1
	return disputes.Restore(s.row)
}

func (s *brokenStore) Get(_ context.Context, _ disputes.Caller, id disputes.ID) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != s.row.ID {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	return disputes.Restore(s.row)
}

func (s *brokenStore) GetByCaseRef(_ context.Context, _ disputes.Caller, caseRef string) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if caseRef == "" || caseRef != s.row.CaseRef {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	return disputes.Restore(s.row)
}

func (s *brokenStore) Update(ctx context.Context, caller disputes.Caller, id disputes.ID, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	if _, err := s.Get(ctx, caller, id); err != nil {
		return disputes.Dispute{}, err
	}
	if err := s.update(s, change); err != nil {
		return disputes.Dispute{}, err
	}
	return s.Get(ctx, caller, id)
}

// decide lets change work on a copy, and keeps nothing.
func (s *brokenStore) decide(change func(*disputes.Dispute) error) (before, after disputes.Stored, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.decideLocked(change)
}

func (s *brokenStore) decideLocked(change func(*disputes.Dispute) error) (before, after disputes.Stored, err error) {
	d, err := disputes.Restore(s.row)
	if err != nil {
		return before, after, err
	}
	before = d.Stored()
	err = change(&d)
	return before, d.Stored(), err
}

// inTurn makes an Update that lets one caller after the other in, as it should. What
// it keeps and what it answers is up to end.
func inTurn(end func(before, after disputes.Stored) (disputes.Stored, error)) func(*brokenStore, func(*disputes.Dispute) error) error {
	return func(s *brokenStore, change func(*disputes.Dispute) error) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		before, after, err := s.decideLocked(change)
		if err != nil {
			return err
		}
		s.row, err = end(before, after)
		return err
	}
}

// complaints runs your test with s and returns everything that it complained about.
// Nothing means that your test passed.
//
// It runs in a bubble of package synctest. In there, a second passes as soon as
// everybody waits. So the people of a crowd always get in each other's way, however
// slow this computer is.
func complaints(t *testing.T, s disputes.Store) (said []string) {
	synctest.Test(t, func(t *testing.T) {
		w := &witness{TB: t}
		done := make(chan struct{})
		go func() { // Fatal ends the goroutine of its test, so the test gets one of its own
			defer close(done)
			defer func() {
				if p := recover(); p != nil {
					w.complain(fmt.Sprintf("panic: %v", p))
				}
			}()
			storetest.Crowd(w, s)
		}()
		<-done
		said = w.said
	})
	return said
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
