package disputes

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound means that no dispute has the id that was asked for.
var ErrNotFound = errors.New("there is no dispute with this id")

// A Store keeps disputes. The service says here what it needs. It doesn't know
// whether that is memory or a database. Package storetest checks every promise.
type Store interface {
	// Add keeps a new dispute and returns it with its id.
	Add(ctx context.Context, d Dispute) (Dispute, error)
	// Get returns ErrNotFound when no dispute has this id.
	Get(ctx context.Context, id string) (Dispute, error)
	// Save puts d in the place of the stored dispute with the same id, and returns
	// ErrNotFound when there is none. It doesn't look whether somebody else changed
	// that one since the last Get, so it can wipe out their change. Chapters 4 and 9
	// fix that.
	Save(ctx context.Context, d Dispute) error
}

// A Service holds what people can do with disputes. Each method is one use.
//
// Nobody has to log in yet, so anyone can read any merchant's dispute (chapter
// 4). Nothing happens by itself when evidence is overdue (chapter 22).
type Service struct {
	store Store
	now   func() time.Time
}

// NewService returns a service that keeps disputes in store. It asks now for
// the time, so a test can use a clock of its own.
func NewService(store Store, now func() time.Time) *Service {
	return &Service{store: store, now: now}
}

// Open starts a dispute. No money is held yet (chapter 12), and nobody tells
// the merchant (chapter 15).
func (s *Service) Open(ctx context.Context, in Details) (Dispute, error) {
	d, err := Open(in, s.now())
	if err != nil {
		return Dispute{}, err
	}
	return s.store.Add(ctx, d)
}

// Get returns one dispute.
func (s *Service) Get(ctx context.Context, id string) (Dispute, error) {
	return s.store.Get(ctx, id)
}

// SendEvidence records the merchant's evidence and returns the dispute with it.
func (s *Service) SendEvidence(ctx context.Context, id, text string) (Dispute, error) {
	d, err := s.store.Get(ctx, id)
	if err != nil {
		return Dispute{}, err
	}
	if err := d.SendEvidence(text, s.now()); err != nil {
		return Dispute{}, err
	}
	// Between the Get above and this Save, another request can do the same.
	if err := s.store.Save(ctx, d); err != nil {
		return Dispute{}, err
	}
	return d, nil
}
