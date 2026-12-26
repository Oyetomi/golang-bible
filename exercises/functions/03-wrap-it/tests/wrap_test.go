package wrap

import (
	"errors"
	"slices"
	"testing"
)

func TestWithLimit(t *testing.T) {
	broken := errors.New("bank offline")
	var paid []int
	pay := WithLimit(1000, func(cents int) error {
		paid = append(paid, cents)
		if cents == 13 {
			return broken
		}
		return nil
	})
	t.Run("a payment at the limit goes through", func(t *testing.T) {
		if err := pay(1000); err != nil {
			t.Errorf("pay(1000) = %v, want no error", err)
		}
	})
	t.Run("a payment above it is refused", func(t *testing.T) {
		if err := pay(1001); !errors.Is(err, ErrLimit) {
			t.Errorf("pay(1001) = %v, want ErrLimit", err)
		}
	})
	t.Run("the wrapped function never sees the refused one", func(t *testing.T) {
		if slices.Contains(paid, 1001) {
			t.Error("the payment of 1001 reached the wrapped function")
		}
	})
	t.Run("errors from inside are passed on", func(t *testing.T) {
		if err := pay(13); !errors.Is(err, broken) {
			t.Errorf("pay(13) = %v, want the wrapped function's error", err)
		}
	})
}
