package retry

import (
	"errors"
	"fmt"
	"testing"
)

func TestDo(t *testing.T) {
	// failing returns a function that fails n times and then works.
	failing := func(n int, calls *int) func() error {
		return func() error {
			*calls++
			if *calls <= n {
				return fmt.Errorf("failure %d", *calls)
			}
			return nil
		}
	}
	t.Run("a success needs only one call", func(t *testing.T) {
		calls := 0
		if err := Do(3, failing(0, &calls)); err != nil || calls != 1 {
			t.Errorf("Do returned %v after %d calls, want no error after 1", err, calls)
		}
	})
	t.Run("it keeps trying until it works", func(t *testing.T) {
		calls := 0
		if err := Do(3, failing(2, &calls)); err != nil || calls != 3 {
			t.Errorf("Do returned %v after %d calls, want no error after 3", err, calls)
		}
	})
	t.Run("the last error is returned", func(t *testing.T) {
		calls := 0
		err := Do(3, failing(9, &calls))
		if err == nil || err.Error() != "failure 3" || calls != 3 {
			t.Errorf("Do returned %v after %d calls, want \"failure 3\" after 3", err, calls)
		}
	})
	t.Run("a permanent error stops it at once", func(t *testing.T) {
		calls := 0
		err := Do(5, func() error { calls++; return fmt.Errorf("card stolen: %w", ErrPermanent) })
		if !errors.Is(err, ErrPermanent) || calls != 1 {
			t.Errorf("Do returned %v after %d calls, want ErrPermanent after 1", err, calls)
		}
	})
}
