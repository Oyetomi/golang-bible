package disputes_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
)

var staff = disputes.Caller{Staff: true}

func TestAccept(t *testing.T) {
	opened := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	ctx := t.Context()
	// start returns a service at 5 March with one dispute, D-1, and the store behind it.
	start := func(t *testing.T) (*disputes.Service, disputes.Store) {
		t.Helper()
		now, store := opened, memstore.New()
		service := disputes.NewService(store, func() time.Time { return now })
		if _, err := service.Open(ctx, staff, disputes.Details{
			MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
		}); err != nil {
			t.Fatal(err)
		}
		now = opened.AddDate(0, 0, 4)
		return service, store
	}
	// is checks what the store has kept for D-1.
	is := func(t *testing.T, store disputes.Store, status disputes.Status, evidence string) {
		t.Helper()
		d, err := store.Get(ctx, staff, "D-1")
		if err != nil {
			t.Fatal(err)
		}
		if d.Status != status || d.Evidence != evidence {
			t.Errorf("the dispute has the status %q and the evidence %q; want %q and %q", d.Status, d.Evidence, status, evidence)
		}
	}

	t.Run("a merchant who gives up ends the dispute", func(t *testing.T) {
		service, store := start(t)
		d, err := service.Accept(ctx, staff, "D-1")
		if err != nil || d.Status != disputes.Accepted || !d.ClosedAt.Equal(opened.AddDate(0, 0, 4)) {
			t.Errorf("Accept on 5 March returned the status %q, closed at %v, and the error %v; want accepted, on 5 March", d.Status, d.ClosedAt, err)
		}
		is(t, store, disputes.Accepted, "")
	})
	t.Run("giving up works after the due moment as well", func(t *testing.T) {
		d := disputes.Dispute{Status: disputes.NeedsEvidence, OpenedAt: opened, EvidenceDueAt: opened.Add(disputes.EvidenceWindow)}
		if err := d.Accept(opened.AddDate(0, 0, 30)); err != nil || d.Status != disputes.Accepted {
			t.Errorf("30 days later, Accept returned the error %v and left the status %q; want none, and accepted", err, d.Status)
		}
	})
	t.Run("after evidence was sent, giving up is refused with ErrAlreadySent", func(t *testing.T) {
		service, store := start(t)
		if _, err := service.SendEvidence(ctx, staff, "D-1", "courier record"); err != nil {
			t.Fatal(err)
		}
		if _, err := service.Accept(ctx, staff, "D-1"); !errors.Is(err, disputes.ErrAlreadySent) {
			t.Errorf("Accept returned the error %v; want ErrAlreadySent", err)
		}
		is(t, store, disputes.EvidenceSent, "courier record")
	})
	t.Run("after giving up, evidence is refused with ErrAlreadyAccepted", func(t *testing.T) {
		service, store := start(t)
		if _, err := service.Accept(ctx, staff, "D-1"); err != nil {
			t.Fatal(err)
		}
		if _, err := service.SendEvidence(ctx, staff, "D-1", "courier record"); !errors.Is(err, disputes.ErrAlreadyAccepted) {
			t.Errorf("SendEvidence returned the error %v; want ErrAlreadyAccepted", err)
		}
		is(t, store, disputes.Accepted, "")
	})
	t.Run("giving up twice is refused with ErrAlreadyAccepted", func(t *testing.T) {
		service, store := start(t)
		if _, err := service.Accept(ctx, staff, "D-1"); err != nil {
			t.Fatal(err)
		}
		if _, err := service.Accept(ctx, staff, "D-1"); !errors.Is(err, disputes.ErrAlreadyAccepted) {
			t.Errorf("the second Accept returned the error %v; want ErrAlreadyAccepted", err)
		}
		is(t, store, disputes.Accepted, "")
	})
	t.Run("evidence that arrives while the merchant is giving up isn't lost", func(t *testing.T) {
		service, store := start(t)
		slow := disputes.NewService(&overtaken{Store: store, by: func() {
			if _, err := service.SendEvidence(ctx, staff, "D-1", "courier record"); err != nil {
				t.Errorf("SendEvidence returned the error %v; want none, because nobody has given up yet", err)
			}
		}}, func() time.Time { return opened.AddDate(0, 0, 4) })
		if _, err := slow.Accept(ctx, staff, "D-1"); !errors.Is(err, disputes.ErrAlreadySent) {
			t.Errorf("the evidence was kept first, and Accept returned the error %v; want ErrAlreadySent", err)
		}
		is(t, store, disputes.EvidenceSent, "courier record")
	})
}

// An overtaken store lets somebody else act once, at the worst moment: after a
// Get has returned the dispute, or right before the first Update.
type overtaken struct {
	disputes.Store
	by func()
}

func (s *overtaken) once() {
	if by := s.by; by != nil {
		s.by = nil
		by()
	}
}

func (s *overtaken) Get(ctx context.Context, caller disputes.Caller, id string) (disputes.Dispute, error) {
	d, err := s.Store.Get(ctx, caller, id)
	s.once()
	return d, err
}

func (s *overtaken) Update(ctx context.Context, caller disputes.Caller, id string, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	s.once()
	return s.Store.Update(ctx, caller, id, change)
}
