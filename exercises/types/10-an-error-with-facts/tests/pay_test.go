package pay

import (
	"errors"
	"fmt"
	"testing"
)

func TestPay(t *testing.T) {
	t.Run("a payment that fits goes through", func(t *testing.T) {
		if left, err := Pay(500, 500); left != 0 || err != nil {
			t.Errorf("Pay(500, 500) = %d, %v; want 0 and no error", left, err)
		}
	})
	left, err := Pay(500, 750)
	t.Run("a refused payment leaves the balance alone", func(t *testing.T) {
		if left != 500 || err == nil {
			t.Errorf("Pay(500, 750) = %d, %v; want 500 and an error", left, err)
		}
	})
	t.Run("the missing amount can be read from the error", func(t *testing.T) {
		short, ok := errors.AsType[*ShortError](fmt.Errorf("checkout: %w", err))
		if !ok {
			t.Fatalf("the error is a %T, want a *ShortError", err)
		}
		if short.Missing != 250 {
			t.Errorf("Missing = %d, want 250", short.Missing)
		}
	})
	t.Run("the message is for people", func(t *testing.T) {
		if got := (&ShortError{Missing: 250}).Error(); got != "250 cents short" {
			t.Errorf("Error() = %q, want \"250 cents short\"", got)
		}
	})
}
