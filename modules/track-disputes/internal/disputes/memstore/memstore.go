// Package memstore keeps disputes in memory, for tests and for trying things out.
// They are gone when the program stops; pgstore keeps them.
package memstore

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"meridian/internal/disputes"
)

// A Store is safe for many goroutines. The web server runs each request in one.
//
// It keeps rows of plain data, as a table does, and no Dispute. So nobody outside
// has a way to what it keeps, and a dispute comes back through Restore, as it does
// from Postgres.
type Store struct {
	mu     sync.Mutex // guards the fields below
	rows   map[disputes.ID]disputes.Stored
	byCase map[string]disputes.ID
	last   int // the number in the newest id
}

// New returns an empty store.
func New() *Store {
	return &Store{rows: map[disputes.ID]disputes.Stored{}, byCase: map[string]disputes.ID{}}
}

// Add gives d the next id, D-1, D-2 and so on, and keeps it.
func (s *Store) Add(_ context.Context, d disputes.Dispute) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := d.Stored()
	if row.CaseRef != "" {
		if _, exists := s.byCase[row.CaseRef]; exists {
			return disputes.Dispute{}, disputes.ErrCaseExists
		}
	}
	s.last++
	row.ID, row.Version = disputes.ID("D-"+strconv.Itoa(s.last)), 1
	kept, err := s.keep(row)
	if err != nil {
		s.last--
		return disputes.Dispute{}, err
	}
	if row.CaseRef != "" {
		s.byCase[row.CaseRef] = row.ID
	}
	return kept, nil
}

// Get returns a dispute of the caller's own, so they can do with it what they like.
func (s *Store) Get(_ context.Context, caller disputes.Caller, id disputes.ID) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(caller, id)
}

// GetByCaseRef returns the dispute opened for this card network case number.
func (s *Store) GetByCaseRef(_ context.Context, caller disputes.Caller, caseRef string) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if caseRef == "" {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	id, ok := s.byCase[caseRef]
	if !ok {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	return s.find(caller, id)
}

// Update keeps the lock from the first look to the last write. So everybody else
// waits, also for other disputes, and change has to be quick.
func (s *Store) Update(_ context.Context, caller disputes.Caller, id disputes.ID, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.find(caller, id)
	if err != nil {
		return disputes.Dispute{}, err
	}
	before := d.Version()
	if err := change(&d); err != nil {
		return disputes.Dispute{}, err
	}
	if d.ID() != id || d.Version() != before {
		return disputes.Dispute{}, fmt.Errorf("a change of dispute %s put %q, version %d, in its place", id, d.ID(), d.Version())
	}
	row := d.Stored()
	row.Version++
	return s.keep(row)
}

func (s *Store) find(caller disputes.Caller, id disputes.ID) (disputes.Dispute, error) {
	row, ok := s.rows[id]
	if !ok {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	d, err := disputes.Restore(row)
	if err != nil {
		return disputes.Dispute{}, err
	}
	if !caller.MaySee(d) {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	return d, nil
}

// keep refuses a row that no dispute can come back from. The table does the same.
func (s *Store) keep(row disputes.Stored) (disputes.Dispute, error) {
	d, err := disputes.Restore(row)
	if err != nil {
		return disputes.Dispute{}, err
	}
	s.rows[row.ID] = row
	return d, nil
}
