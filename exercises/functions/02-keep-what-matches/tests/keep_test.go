package keep

import (
	"slices"
	"strings"
	"testing"
)

func TestKeep(t *testing.T) {
	t.Run("only matching items stay", func(t *testing.T) {
		if got, want := Keep([]int{5, 12, 8}, func(n int) bool { return n > 6 }), []int{12, 8}; !slices.Equal(got, want) {
			t.Errorf("kept %v, want %v", got, want)
		}
	})
	t.Run("it works for other types too", func(t *testing.T) {
		got := Keep([]string{"card", "cash", "bank"}, func(s string) bool { return strings.HasPrefix(s, "ca") })
		if want := []string{"card", "cash"}; !slices.Equal(got, want) {
			t.Errorf("kept %v, want %v", got, want)
		}
	})
	t.Run("the original list is not changed", func(t *testing.T) {
		in := []int{1, 9, 2, 8}
		Keep(in, func(n int) bool { return n > 5 })
		if want := []int{1, 9, 2, 8}; !slices.Equal(in, want) {
			t.Errorf("the original is now %v, want %v", in, want)
		}
	})
	t.Run("nothing matching gives an empty list", func(t *testing.T) {
		if got := Keep([]int{1, 2}, func(int) bool { return false }); len(got) != 0 {
			t.Errorf("kept %v, want nothing", got)
		}
	})
}
