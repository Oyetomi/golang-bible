package stream

import (
	"slices"
	"testing"
	"time"
)

func collect(t *testing.T, in <-chan int) []int {
	t.Helper()
	var got []int
	for {
		select {
		case p, open := <-in:
			if !open {
				return got
			}
			got = append(got, p)
		case <-time.After(time.Second):
			t.Fatalf("received %v, then waited a second for a value or a close", got)
		}
	}
}

func TestStream(t *testing.T) {
	t.Run("every payment arrives and then it ends", func(t *testing.T) {
		if got, want := collect(t, Stream([]int{5, 7, 9})), []int{5, 7, 9}; !slices.Equal(got, want) {
			t.Errorf("received %v, want %v", got, want)
		}
	})
	t.Run("no payments ends at once", func(t *testing.T) {
		if got := collect(t, Stream(nil)); got != nil {
			t.Errorf("received %v, want nothing", got)
		}
	})
}
