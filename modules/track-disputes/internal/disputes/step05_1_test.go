package disputes_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"meridian/internal/disputes"
)

// A netError stands for an error from far below, such as one of the database.
type netError struct{ address string }

func (e *netError) Error() string { return "dial " + e.address + ": connection refused" }

func TestErrors(t *testing.T) {
	const address = "10.0.0.7:5432"
	busy := func() error {
		// The way that an error takes through a store: two layers add what they know.
		below := fmt.Errorf("lock dispute D-17: %w", &netError{address})
		return fmt.Errorf("send evidence: %w", disputes.ErrBusy.Because(below))
	}
	t.Run("with a cause, the text for our log says both what callers hear and what happened", func(t *testing.T) {
		said := busy().Error()
		for _, part := range []string{disputes.ErrBusy.Text, "lock dispute D-17", address} {
			if !strings.Contains(said, part) {
				t.Errorf("ErrBusy.Because(...) says %q; want %q in it", said, part)
			}
		}
	})
	t.Run("the text for callers doesn't change, whatever the cause was", func(t *testing.T) {
		e, ok := errors.AsType[*disputes.Error](busy())
		if !ok {
			t.Fatal("errors.AsType finds no *disputes.Error in ErrBusy.Because(...)")
		}
		if e.Code != "busy" || e.Text != disputes.ErrBusy.Text || strings.Contains(e.Text, address) {
			t.Errorf("with a cause, ErrBusy has the code %q and the text %q; want %q and %q", e.Code, e.Text, "busy", disputes.ErrBusy.Text)
		}
	})
	t.Run("ErrBusy with a cause is still ErrBusy, and nothing else", func(t *testing.T) {
		if !errors.Is(busy(), disputes.ErrBusy) {
			t.Error("errors.Is(ErrBusy.Because(...), ErrBusy) is false; want true")
		}
		if errors.Is(busy(), disputes.ErrTooLate) {
			t.Error("errors.Is(ErrBusy.Because(...), ErrTooLate) is true; want false")
		}
	})
	t.Run("errors.As can still find the cause", func(t *testing.T) {
		if cause, ok := errors.AsType[*netError](busy()); !ok || cause.address != address {
			t.Error("errors.AsType doesn't find the error from below in ErrBusy.Because(...); give *Error an Unwrap method")
		}
	})
	t.Run("a cause stays with its own request, and ErrBusy itself never changes", func(t *testing.T) {
		before := disputes.ErrBusy.Error()
		var wg sync.WaitGroup
		wrong := make([]string, 8)
		for i := range wrong {
			wg.Go(func() {
				mine := fmt.Sprintf("lock dispute D-%d", i)
				for range 100 {
					if said := disputes.ErrBusy.Because(errors.New(mine)).Error(); !strings.HasSuffix(said, mine) {
						wrong[i] = fmt.Sprintf("the cause was %q, and the error says %q", mine, said)
					}
				}
			})
		}
		wg.Wait()
		for _, text := range wrong {
			if text != "" {
				t.Error(text)
				break
			}
		}
		if after := disputes.ErrBusy.Error(); after != before {
			t.Errorf("ErrBusy said %q before, and now it says %q. Every request shares it, so Because must not change it", before, after)
		}
	})
	t.Run("KindOf finds the kind behind any wrapping", func(t *testing.T) {
		_, invalid := disputes.Open(disputes.Details{}, opened)
		for _, tc := range []struct {
			err  error
			want disputes.Kind
		}{
			{disputes.ErrNotFound, disputes.KindNotFound},
			{disputes.ErrNotAllowed, disputes.KindForbidden},
			{disputes.ErrTooLate, disputes.KindRefused},
			{disputes.ErrAlreadySent, disputes.KindRefused},
			{disputes.ErrAlreadyAccepted, disputes.KindRefused},
			{busy(), disputes.KindConflict},
			{invalid, disputes.KindInvalid},
		} {
			if got := disputes.KindOf(fmt.Errorf("send evidence: %w", tc.err)); got != tc.want {
				t.Errorf("KindOf an error that wraps %q is %q; want %q", tc.err, got, tc.want)
			}
		}
	})
	t.Run("whatever nobody has prepared for callers is broken", func(t *testing.T) {
		for _, err := range []error{
			&netError{address},
			fmt.Errorf("get dispute D-17: %w", &netError{address}),
			&disputes.Error{Code: "made_in_a_hurry", Text: "somebody forgot the kind"},
		} {
			if got := disputes.KindOf(err); got != disputes.KindBroken {
				t.Errorf("KindOf(%q) is %q; want %q", err, got, disputes.KindBroken)
			}
		}
	})
}
