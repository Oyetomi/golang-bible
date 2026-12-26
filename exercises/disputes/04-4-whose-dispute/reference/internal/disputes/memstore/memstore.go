// Package memstore keeps disputes in memory, for tests and for trying things out.
// They are gone when the program stops; pgstore keeps them.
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
	d.ID, d.Version = "D-"+strconv.Itoa(s.last), 1
	s.byID[d.ID] = d
	return d, nil
}

// Get returns a copy of the dispute, so whoever gets it can change it freely.
func (s *Store) Get(_ context.Context, caller disputes.Caller, id string) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if !ok || !caller.MaySee(d) {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	return d, nil
}

// Update keeps the lock from the first look to the last write. So everybody else
// waits, also for other disputes, and change has to be quick.
func (s *Store) Update(_ context.Context, caller disputes.Caller, id string, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if !ok || !caller.MaySee(d) {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	if err := change(&d); err != nil {
		return disputes.Dispute{}, err
	}
	d.Version = s.byID[id].Version + 1
	s.byID[id] = d
	return d, nil
}
