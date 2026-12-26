// Package memstore keeps disputes in memory. They are gone when the program
// stops. Chapter 3 moves them to a database.
package memstore

import (
	"context"
	"strconv"
	"sync"

	"meridian/internal/disputes"
)

// A Store is safe for many goroutines. The web server runs each request in one.
type Store struct {
	mu   sync.Mutex // guards the fields below
	byID map[string]disputes.Dispute
	last int // the number in the newest id
}

// New returns an empty store.
func New() *Store {
	return &Store{byID: map[string]disputes.Dispute{}}
}

// Add gives d the next id, D-1, D-2 and so on, and keeps it.
func (s *Store) Add(_ context.Context, d disputes.Dispute) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last++
	d.ID = "D-" + strconv.Itoa(s.last)
	s.byID[d.ID] = d
	return d, nil
}

// Get returns a copy of the dispute, so a caller can change it freely.
func (s *Store) Get(_ context.Context, id string) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if !ok {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	return d, nil
}

// Save overwrites the stored dispute without looking at it. The lock keeps the
// map in one piece; it can't tell that d was worked out from an old copy.
func (s *Store) Save(_ context.Context, d disputes.Dispute) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[d.ID] = d
	return nil
}
