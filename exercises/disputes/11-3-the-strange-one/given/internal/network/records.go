package network

import (
	"context"
	"sync"
	"time"
)

// PassedOn: the card network has the merchant's evidence for one round. A dispute
// knows nothing of it, because no rule about the merchant depends on it. For us it
// decides whether anybody still has to hurry.
type PassedOn struct {
	Ref
	At      time.Time // when the network had it, by the network's clock
	Receipt string    // the network's number for it, to quote on the telephone
}

// Records keep what this package has to remember.
type Records interface {
	// Keep writes p down. A second one for the same round changes nothing.
	Keep(ctx context.Context, p PassedOn) error
	// Find looks for the evidence of one round. It returns false when none was
	// passed on, as far as we know.
	Find(ctx context.Context, ref Ref) (PassedOn, bool, error)
}

// MemoryRecords forget everything when the program stops.
type MemoryRecords struct {
	mu    sync.Mutex
	byRef map[Ref]PassedOn
}

// NewMemoryRecords returns empty records.
func NewMemoryRecords() *MemoryRecords {
	return &MemoryRecords{byRef: map[Ref]PassedOn{}}
}

// Keep implements Records.
func (m *MemoryRecords) Keep(_ context.Context, p PassedOn) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byRef[p.Ref]; !ok {
		m.byRef[p.Ref] = p
	}
	return nil
}

// Find implements Records.
func (m *MemoryRecords) Find(_ context.Context, ref Ref) (PassedOn, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.byRef[ref]
	return p, ok, nil
}
