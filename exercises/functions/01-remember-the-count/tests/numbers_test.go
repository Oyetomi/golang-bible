package numbers

import "testing"

func TestNumbers(t *testing.T) {
	t.Run("each call gives the next number", func(t *testing.T) {
		next := Numbers()
		for want := 1; want <= 3; want++ {
			if got := next(); got != want {
				t.Fatalf("call %d returned %d", want, got)
			}
		}
	})
	t.Run("two shops count separately", func(t *testing.T) {
		a, b := Numbers(), Numbers()
		a()
		a()
		if got := b(); got != 1 {
			t.Errorf("the second shop starts at %d, want 1", got)
		}
	})
}
