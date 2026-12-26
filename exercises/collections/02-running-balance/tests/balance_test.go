package balance

import (
	"slices"
	"testing"
)

func TestRunning(t *testing.T) {
	t.Run("each entry is the balance so far", func(t *testing.T) {
		in, want := []int{100, -30, 50}, []int{100, 70, 120}
		if got := Running(in); !slices.Equal(got, want) {
			t.Errorf("Running(%v) = %v, want %v", in, got, want)
		}
	})
	t.Run("no changes means no balances", func(t *testing.T) {
		if got := Running(nil); len(got) != 0 {
			t.Errorf("Running(nil) = %v, want nothing", got)
		}
	})
	t.Run("the space is reserved once", func(t *testing.T) {
		in := make([]int, 1000)
		if allocs := testing.AllocsPerRun(20, func() { Running(in) }); allocs > 1 {
			t.Errorf("Running allocated memory %.0f times for 1000 changes, want once", allocs)
		}
	})
}
