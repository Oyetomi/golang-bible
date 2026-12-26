package largest

import (
	"reflect"
	"testing"
)

func TestLargest(t *testing.T) {
	t.Run("one amount is its own largest", func(t *testing.T) {
		if got := Largest(5); got != 5 {
			t.Errorf("Largest(5) = %d, want 5", got)
		}
	})
	t.Run("the largest can be anywhere", func(t *testing.T) {
		if got := Largest(3, 9, 4); got != 9 {
			t.Errorf("Largest(3, 9, 4) = %d, want 9", got)
		}
	})
	t.Run("it doesn't have to be the last one either", func(t *testing.T) {
		if got := Largest(8, 1, 2); got != 8 {
			t.Errorf("Largest(8, 1, 2) = %d, want 8", got)
		}
	})
	t.Run("all negative amounts work", func(t *testing.T) {
		if got := Largest(-7, -3); got != -3 {
			t.Errorf("Largest(-7, -3) = %d, want -3", got)
		}
	})
	t.Run("a call with no amounts does not compile", func(t *testing.T) {
		if fn := reflect.TypeOf(Largest); fn.NumIn() != 2 || !fn.IsVariadic() {
			t.Errorf("the signature is %v, which still allows Largest()", fn)
		}
	})
}
