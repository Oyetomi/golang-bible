package store

import (
	"errors"
	"sync"
	"time"
)

var ErrTTL = errors.New("negative TTL")

type entry struct {
	value   string
	expires time.Time // zero means never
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
	if ttl < 0 {
		return ErrTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var expires time.Time
	if ttl > 0 {
		expires = s.now().Add(ttl)
	}
	s.items[key] = entry{value: value, expires: expires}
	return nil
}

// Get returns the value under key, and whether it is there and still alive.
func (s *Store) Get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[key]
	if !ok {
		return "", false
	}
	// "Not before the deadline" includes the deadline itself.
	if !item.expires.IsZero() && !s.now().Before(item.expires) {
		delete(s.items, key)
		return "", false
	}
	return item.value, true
}
