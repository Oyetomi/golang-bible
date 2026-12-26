package store

import (
	"errors"
	"sync"
	"time"
)

var ErrTTL = errors.New("negative TTL")

type entry struct {
	value   string
	expires time.Time
}

// A Store keeps values under a key until their lifetime ends. Several
// goroutines can use it at once.
type Store struct {
	mu    sync.Mutex
	items map[string]entry
	now   func() time.Time
}

// New returns an empty Store that asks now for the current time.
func New(now func() time.Time) *Store {
	return &Store{items: make(map[string]entry), now: now}
}

// Put saves value under key for the length of ttl. Zero means forever.
func (s *Store) Put(key, value string, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// TODO: refuse a negative ttl, and remember when the value expires.
	s.items[key] = entry{value: value}
	return nil
}

// Get returns the value under key, and whether it is there and still alive.
func (s *Store) Get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[key]
	// TODO: an expired value is missing, from its exact deadline on.
	return item.value, ok
}
