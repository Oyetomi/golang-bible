package disputes_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/cqrs"
	"meridian/internal/disputes/memstore"
)

func TestSelectiveRetry(t *testing.T) {
	t.Run("ErrBusy is retried and succeeds once the lock clears", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			calls := 0
			h := cqrs.Chain(
				cqrs.HandlerFunc[string, string](func(context.Context, string) (string, error) {
					calls++
					if calls < 3 {
						return "", fmt.Errorf("lock D-17: %w", disputes.ErrBusy)
					}
					return "done", nil
				}),
				cqrs.Retry[string, string](3, 10*time.Millisecond, disputes.IsRetryable),
			)
			got, err := h.Handle(t.Context(), "go")
			if err != nil || got != "done" || calls != 3 {
				t.Fatalf("got (%q, %v) after %d calls; want (done, nil) after 3 calls", got, err, calls)
			}
		})
	})

	for name, refusal := range map[string]error{
		"ErrOutdated shares KindConflict with ErrBusy, yet retrying a stale seen_version can never succeed": disputes.ErrOutdated,
		"ErrTooMuch refuses early credits above the disputed amount and must never be retried":              disputes.ErrTooMuch,
		"ErrNotWon refuses a second round on an un-won dispute and must never be retried":                   disputes.ErrNotWon,
		"ErrNoFurtherRound is permanent":             disputes.ErrNoFurtherRound,
		"ErrAlreadySent is permanent":                disputes.ErrAlreadySent,
		"ErrAlreadyAccepted is permanent":            disputes.ErrAlreadyAccepted,
		"ErrAlreadyDecided is permanent":             disputes.ErrAlreadyDecided,
		"ErrNoEvidence is permanent":                 disputes.ErrNoEvidence,
		"ErrTooLate is permanent":                    disputes.ErrTooLate,
		"ErrNotFound is permanent":                   disputes.ErrNotFound,
		"ErrNotAllowed is permanent":                 disputes.ErrNotAllowed,
		"unknown errors must not be retried blindly": errors.New("broken"),
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			h := cqrs.Chain(
				cqrs.HandlerFunc[string, string](func(context.Context, string) (string, error) {
					calls++
					return "", refusal
				}),
				cqrs.Retry[string, string](4, time.Millisecond, disputes.IsRetryable),
			)
			_, err := h.Handle(t.Context(), "go")
			if !errors.Is(err, refusal) {
				t.Fatalf("returned %v; want %v", err, refusal)
			}
			if calls != 1 {
				t.Errorf("command ran %d times on %v; want 1 — %s", calls, refusal, name)
			}
		})
	}

	t.Run("cancelled context stops retrying immediately", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			calls := 0
			h := cqrs.Chain(
				cqrs.HandlerFunc[string, string](func(context.Context, string) (string, error) {
					calls++
					go func() {
						time.Sleep(5 * time.Millisecond)
						cancel()
					}()
					return "", disputes.ErrBusy
				}),
				cqrs.Retry[string, string](5, time.Minute, disputes.IsRetryable),
			)
			start := time.Now()
			_, err := h.Handle(ctx, "go")
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("returned %v; want context.Canceled", err)
			}
			if took := time.Since(start); took >= time.Second {
				t.Errorf("Retry waited %v after cancel; want immediate stop", took)
			}
			if calls != 1 {
				t.Errorf("called %d times; want 1", calls)
			}
		})
	})

	t.Run("App does not retry GiveEarlyCredit on ErrOutdated or ErrTooMuch, nor OpenSecondRound on ErrNotWon", func(t *testing.T) {
		march1 := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
		counting := &countingStore{Store: memstore.New()}
		svc := disputes.NewService(counting, func() time.Time { return march1 })
		app := disputes.NewApp(svc, disputes.AppOptions{RetryTries: 4, RetryPause: time.Millisecond})

		staff := disputes.Caller{Staff: true}
		d, err := app.Open.Handle(t.Context(), disputes.OpenDisputeCmd{
			Caller: staff,
			Details: disputes.Details{
				MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received",
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		// ErrOutdated: seen_version 99 != 1.
		stale := int64(99)
		counting.updates = 0
		_, err = app.GiveEarlyCredit.Handle(t.Context(), disputes.GiveEarlyCreditCmd{
			Caller: staff, ID: d.ID(), Credit: disputes.CreditDetails{ID: "F-1", AmountMinor: 1000, Currency: "USD"}, SeenVersion: &stale,
		})
		if !errors.Is(err, disputes.ErrOutdated) || counting.updates != 1 {
			t.Errorf("ErrOutdated: err=%v updates=%d; want ErrOutdated with 1 attempt (must not retry stale version)", err, counting.updates)
		}

		// ErrTooMuch: 5000 > 4250.
		counting.updates = 0
		_, err = app.GiveEarlyCredit.Handle(t.Context(), disputes.GiveEarlyCreditCmd{
			Caller: staff, ID: d.ID(), Credit: disputes.CreditDetails{ID: "F-2", AmountMinor: 5000, Currency: "USD"},
		})
		if !errors.Is(err, disputes.ErrTooMuch) || counting.updates != 1 {
			t.Errorf("ErrTooMuch: err=%v updates=%d; want ErrTooMuch with 1 attempt", err, counting.updates)
		}

		// ErrNotWon: dispute is still needs_evidence.
		counting.updates = 0
		_, err = app.OpenSecondRound.Handle(t.Context(), disputes.OpenSecondRoundCmd{
			Caller: staff, ID: d.ID(), OpenedAt: march1.Add(24 * time.Hour),
		})
		if !errors.Is(err, disputes.ErrNotWon) || counting.updates != 1 {
			t.Errorf("ErrNotWon: err=%v updates=%d; want ErrNotWon with 1 attempt", err, counting.updates)
		}
	})
}

type countingStore struct {
	disputes.Store
	updates int
}

func (c *countingStore) Update(ctx context.Context, caller disputes.Caller, id disputes.ID, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	c.updates++
	return c.Store.Update(ctx, caller, id, change)
}
