package prices

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestPrices(t *testing.T) {
	lookup := func(item string) int {
		time.Sleep(time.Second)
		return len(item)
	}
	t.Run("every price arrives in the original order", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			defer time.Sleep(time.Minute) // let goroutines nobody waited for finish
			if got, want := Prices([]string{"a", "bbb", "cc"}, lookup), []int{1, 3, 2}; !slices.Equal(got, want) {
				t.Errorf("Prices = %v, want %v", got, want)
			}
		})
	})
	t.Run("the lookups happen at the same time", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			defer time.Sleep(time.Minute)
			start := time.Now() // a fake clock: these seconds pass instantly
			got := Prices([]string{"a", "b", "c", "d"}, lookup)
			if took := time.Since(start); took != time.Second || slices.Contains(got, 0) {
				t.Errorf("four lookups of 1s took %v and gave %v, want 1s and four prices", took, got)
			}
		})
	})
}
