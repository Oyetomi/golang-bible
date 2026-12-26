package price

import "testing"

func TestFinal(t *testing.T) {
	t.Run("a member gets ten percent off", func(t *testing.T) {
		if got := Final(1000, true); got != 900 {
			t.Errorf("Final(1000, true) = %d, want 900", got)
		}
	})
	t.Run("everyone else pays the list price", func(t *testing.T) {
		if got := Final(1000, false); got != 1000 {
			t.Errorf("Final(1000, false) = %d, want 1000", got)
		}
	})
}
