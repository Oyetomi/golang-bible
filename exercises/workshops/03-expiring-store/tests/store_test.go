package store

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// A clock only moves when the test moves it.
type clock struct{ time time.Time }

func (c *clock) now() time.Time { return c.time }

func newStore() (*Store, *clock) {
	c := &clock{time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)}
	return New(c.now), c
}

func put(t *testing.T, s *Store, key, value string, ttl time.Duration) {
	t.Helper()
	if err := s.Put(key, value, ttl); err != nil {
		t.Fatalf("Put(%q, %q, %v) = %v, want no error", key, value, ttl, err)
	}
}

// expect checks Get. An empty want means the key must be missing.
func expect(t *testing.T, s *Store, when, key, want string) {
	t.Helper()
	got, ok := s.Get(key)
	switch {
	case want == "" && ok:
		t.Errorf("%s, Get(%q) = %q, true; want it to be missing", when, key, got)
	case want != "" && (got != want || !ok):
		t.Errorf("%s, Get(%q) = %q, %v; want %q, true", when, key, got, ok, want)
	}
}

func TestStore(t *testing.T) {
	t.Run("a key that was never saved is missing", func(t *testing.T) {
		s, _ := newStore()
		expect(t, s, "in an empty store", "session", "")
	})
	t.Run("a value can be read until just before its deadline", func(t *testing.T) {
		s, c := newStore()
		put(t, s, "session", "alice", time.Minute)
		expect(t, s, "right after Put", "session", "alice")
		c.time = c.time.Add(time.Minute - time.Nanosecond)
		expect(t, s, "a nanosecond before the deadline", "session", "alice")
	})
	t.Run("a value is gone at its exact deadline and stays gone", func(t *testing.T) {
		s, c := newStore()
		put(t, s, "session", "alice", time.Minute)
		c.time = c.time.Add(time.Minute)
		expect(t, s, "at the deadline", "session", "")
		expect(t, s, "at the deadline, asked again", "session", "")
	})
	t.Run("a lifetime of zero never ends", func(t *testing.T) {
		s, c := newStore()
		put(t, s, "logo", "gopher", 0)
		c.time = c.time.AddDate(100, 0, 0)
		expect(t, s, "a hundred years later", "logo", "gopher")
	})
	t.Run("a new value doesn't inherit the old deadline", func(t *testing.T) {
		s, c := newStore()
		put(t, s, "key", "old", time.Second)
		put(t, s, "key", "new", 0)
		c.time = c.time.Add(time.Hour)
		expect(t, s, "an hour after the old value would have expired", "key", "new")
	})
	t.Run("a negative lifetime is refused", func(t *testing.T) {
		s, _ := newStore()
		if err := s.Put("key", "bad", -time.Second); !errors.Is(err, ErrTTL) {
			t.Errorf("Put with a lifetime of -1s returned the error %v, want %q", err, ErrTTL)
		}
		expect(t, s, "after the refused Put", "key", "")
	})
	t.Run("a refused value leaves the old one in place", func(t *testing.T) {
		s, _ := newStore()
		put(t, s, "key", "good", 0)
		s.Put("key", "bad", -time.Second)
		expect(t, s, "after the refused Put", "key", "good")
	})
}

// This comes last: without a lock Go can stop the whole program here.
func TestStoreTogether(t *testing.T) {
	t.Run("eight goroutines can use the store at once", func(t *testing.T) {
		s := New(time.Now)
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				for range 100 {
					if err := s.Put("shared", "value", time.Hour); err != nil {
						t.Errorf("Put = %v, want no error", err)
					}
					expect(t, s, "after Put", "shared", "value")
				}
			})
		}
		wg.Wait()
	})
}
