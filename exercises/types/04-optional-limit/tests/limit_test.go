package limit

import "testing"

func TestLimit(t *testing.T) {
	t.Run("no custom limit means the standard one", func(t *testing.T) {
		if got := Limit(nil); got != 100_000 {
			t.Errorf("Limit(nil) = %d, want 100000", got)
		}
	})
	t.Run("a custom limit is used", func(t *testing.T) {
		if got := Limit(Custom(2500)); got != 2500 {
			t.Errorf("Limit(Custom(2500)) = %d, want 2500", got)
		}
	})
	t.Run("a limit of zero blocks everything", func(t *testing.T) {
		if got := Limit(Custom(0)); got != 0 {
			t.Errorf("Limit(Custom(0)) = %d, want 0", got)
		}
	})
	t.Run("each customer has a separate limit", func(t *testing.T) {
		a, b := Custom(1), Custom(1)
		if a == nil || b == nil {
			t.Fatal("Custom returned nil")
		}
		if a == b {
			t.Error("two calls to Custom returned the same address")
		}
	})
}
