package disputes_test

import (
	"errors"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
)

func TestCaller(t *testing.T) {
	acme, harbour := disputes.Caller{MerchantID: "M-4"}, disputes.Caller{MerchantID: "M-9"}
	details := disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"}
	ctx := t.Context()
	start := func(t *testing.T) *disputes.Service {
		t.Helper()
		service := disputes.NewService(memstore.New(), time.Now)
		if _, err := service.Open(ctx, staff, details); err != nil {
			t.Fatal(err)
		}
		return service
	}
	t.Run("a merchant reads and answers its own dispute", func(t *testing.T) {
		service := start(t)
		if _, err := service.Get(ctx, acme, "D-1"); err != nil {
			t.Errorf("M-4 asked for its own dispute and got the error %v; want none", err)
		}
		if _, err := service.SendEvidence(ctx, acme, "D-1", "courier record"); err != nil {
			t.Errorf("M-4 sent evidence for its own dispute and got the error %v; want none", err)
		}
	})
	t.Run("whatever another merchant tries, the dispute isn't there", func(t *testing.T) {
		service := start(t)
		_, read := service.Get(ctx, harbour, "D-1")
		_, sent := service.SendEvidence(ctx, harbour, "D-1", "nonsense")
		_, gaveUp := service.Accept(ctx, harbour, "D-1")
		for what, err := range map[string]error{"read it": read, "sent evidence": sent, "gave it up": gaveUp} {
			if !errors.Is(err, disputes.ErrNotFound) {
				t.Errorf("the dispute belongs to M-4. M-9 %s and got the error %v; want ErrNotFound", what, err)
			}
		}
		if d, err := service.Get(ctx, staff, "D-1"); err != nil || d.Version() != 1 {
			t.Errorf("after that, the dispute has version %d (error: %v); want 1, because nothing has changed", d.Version(), err)
		}
	})
	t.Run("only staff open disputes", func(t *testing.T) {
		service := start(t)
		if _, err := service.Open(ctx, acme, details); !errors.Is(err, disputes.ErrNotAllowed) {
			t.Errorf("M-4 opened a dispute and got the error %v; want ErrNotAllowed", err)
		}
	})
}
