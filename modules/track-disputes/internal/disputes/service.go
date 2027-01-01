package disputes

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound means that this caller has no dispute with the id that was asked for.
var ErrNotFound = &Error{Kind: KindNotFound, Code: "not_found", Text: "there is no dispute with this id"}

// ErrBusy means that somebody else was changing the same dispute for too long.
// Nothing was changed, and the same request can work a moment later.
var ErrBusy = &Error{Kind: KindConflict, Code: "busy", Text: "somebody else is changing this dispute; try again in a moment"}

// ErrOutdated means that the dispute isn't the one any more that the caller looked at.
// The same request will never work, because the version only goes up.
var ErrOutdated = &Error{Kind: KindConflict, Code: "outdated", Text: "this dispute has changed since you looked at it; look again, and decide again"}

// ErrCaseExists means a dispute with this card network case number is already stored.
// Service.Open turns it into returning the existing dispute so repeated CHARGEBACK notices are harmless.
var ErrCaseExists = &Error{Kind: KindConflict, Code: "case_exists", Text: "a dispute for this card network case already exists"}

// A Store keeps disputes. The service says here what it needs. It doesn't know
// whether that is memory or a database. Package storetest checks every promise.
type Store interface {
	// Add keeps a new dispute and returns it with its id and with version 1.
	// When d has a non-empty CaseRef that is already kept, Add returns ErrCaseExists.
	Add(ctx context.Context, d Dispute) (Dispute, error)
	// Get returns ErrNotFound when this caller has no dispute with this id. It never
	// says whether somebody else has one.
	Get(ctx context.Context, caller Caller, id ID) (Dispute, error)
	// GetByCaseRef returns the dispute for this card network case number, or ErrNotFound.
	GetByCaseRef(ctx context.Context, caller Caller, caseRef string) (Dispute, error)
	// Update finds the same disputes as Get. It reads one, lets change decide about it
	// as it is now, and keeps what change made of it. Nobody else can change it in
	// between. When change returns an error, nothing is kept, and Update returns that
	// error. Otherwise the version goes up by one. When its turn doesn't come,
	// Update returns ErrBusy with the cause.
	//
	// A store may call change again, on a newer copy, before it keeps anything. So
	// change only calls the methods of the dispute. It never talks to anybody else,
	// and it never puts another dispute in the place of this one.
	Update(ctx context.Context, caller Caller, id ID, change func(*Dispute) error) (Dispute, error)
}

// A Service holds what people can do with disputes. Each method is one use.
//
// Each method is told who is asking. Nothing happens by itself when evidence is
// overdue (chapter 22).
type Service struct {
	store Store
	now   func() time.Time
}

// NewService returns a service that keeps disputes in store. It asks now for
// the time, so a test can use a clock of its own.
func NewService(store Store, now func() time.Time) *Service {
	return &Service{store: store, now: now}
}

// Open starts a dispute. Only staff or the card network layer can, never a merchant.
// Holding the money and telling the merchant is other people's work, and cmd/disputesd
// brings them together. When in.CaseRef is already stored, Open returns that dispute
// without creating a second one.
func (s *Service) Open(ctx context.Context, caller Caller, in Details) (Dispute, error) {
	if !caller.Staff && !caller.Network {
		return Dispute{}, ErrNotAllowed
	}
	d, err := Open(in, s.now())
	if err != nil {
		return Dispute{}, err
	}
	kept, err := s.store.Add(ctx, d)
	if errors.Is(err, ErrCaseExists) && d.CaseRef() != "" {
		return s.store.GetByCaseRef(ctx, caller, d.CaseRef())
	}
	return kept, err
}

// Get returns one dispute.
func (s *Service) Get(ctx context.Context, caller Caller, id ID) (Dispute, error) {
	return s.store.Get(ctx, caller, id)
}

// GetByCaseRef returns the dispute opened for one card network case number.
func (s *Service) GetByCaseRef(ctx context.Context, caller Caller, caseRef string) (Dispute, error) {
	return s.store.GetByCaseRef(ctx, caller, caseRef)
}

// SendEvidence records the merchant's evidence and returns the dispute with it.
func (s *Service) SendEvidence(ctx context.Context, caller Caller, id ID, text string) (Dispute, error) {
	return s.store.Update(ctx, caller, id, func(d *Dispute) error {
		return d.SendEvidence(text, s.now())
	})
}

// Accept ends a dispute, because the merchant gives up.
func (s *Service) Accept(ctx context.Context, caller Caller, id ID) (Dispute, error) {
	return s.store.Update(ctx, caller, id, func(d *Dispute) error {
		return d.Accept(s.now())
	})
}

// RecordOutcome ends a dispute the way the card network decided: "won" or "lost".
func (s *Service) RecordOutcome(ctx context.Context, caller Caller, id ID, outcome string) (Dispute, error) {
	if !caller.Staff && !caller.Network {
		return Dispute{}, ErrNotAllowed
	}
	var end func(*Dispute, time.Time) error
	switch outcome {
	case Won.String():
		end = (*Dispute).Win
	case Lost.String():
		end = (*Dispute).Lose
	default:
		return Dispute{}, invalid(FieldError{Field: "outcome", Message: "must be won or lost"})
	}
	return s.store.Update(ctx, caller, id, func(d *Dispute) error { return end(d, s.now()) })
}

// Withdraw ends a dispute as won because the cardholder withdrew the claim. It works
// both before and after the merchant sends evidence.
func (s *Service) Withdraw(ctx context.Context, caller Caller, id ID) (Dispute, error) {
	if !caller.Staff && !caller.Network {
		return Dispute{}, ErrNotAllowed
	}
	return s.store.Update(ctx, caller, id, func(d *Dispute) error {
		return d.Withdraw(s.now())
	})
}

// OpenSecondRound opens a won dispute again, because the card network says so. opened is
// the network's moment.
//
// The same request can be sent again. The second one changes nothing, and gets the
// dispute as it is by then.
func (s *Service) OpenSecondRound(ctx context.Context, caller Caller, id ID, opened time.Time) (Dispute, error) {
	if !caller.Staff && !caller.Network {
		return Dispute{}, ErrNotAllowed
	}
	var found Dispute
	kept, err := s.store.Update(ctx, caller, id, func(d *Dispute) error {
		found = *d
		return d.OpenSecondRound(opened, s.now())
	})
	if errors.Is(err, ErrRoundOpened) {
		return found, nil
	}
	return kept, err
}

// GiveEarlyCredit gives the merchant a part of the money back before the outcome. Only
// staff can (never the card network layer).
//
// seen is the version of the dispute that the caller looked at before deciding, or nil
// when they don't say.
func (s *Service) GiveEarlyCredit(ctx context.Context, caller Caller, id ID, in CreditDetails, seen *int64) (Dispute, error) {
	if !caller.Staff {
		return Dispute{}, ErrNotAllowed
	}
	var found Dispute
	kept, err := s.store.Update(ctx, caller, id, func(d *Dispute) error {
		found = *d
		c, err := NewEarlyCredit(in, s.now())
		if err != nil {
			return err
		}
		if err := d.GiveEarlyCredit(c); err != nil {
			return err
		}
		// This comes last. When the first try of a request worked and its answer got lost,
		// that try has raised the version, and the second one shouldn't fail because of it.
		if seen != nil && *seen != d.Version() {
			return ErrOutdated
		}
		return nil
	})
	if errors.Is(err, ErrGivenBefore) {
		return found, nil // they asked for this credit, and it's there
	}
	return kept, err
}
