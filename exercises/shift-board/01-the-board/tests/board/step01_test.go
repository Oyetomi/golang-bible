package board_test

import (
	"slices"
	"sync"
	"testing"

	"shiftboard/board"
)

func TestBoard(t *testing.T) {
	t.Run("a new shift gets an id and is open", func(t *testing.T) {
		got, err := board.New().Add("Saturday", "barista")
		want := board.Shift{ID: 1, Day: "Saturday", Role: "barista"}
		if got != want || err != nil {
			t.Errorf("Add(\"Saturday\", \"barista\") = %+v, %v; want %+v and no error", got, err, want)
		}
	})
	t.Run("the list keeps the order the shifts were added in", func(t *testing.T) {
		b := board.New()
		b.Add("Sunday", "cook")
		b.Add("Friday", "barista")
		b.Add("Saturday", "waiter")
		want := []board.Shift{
			{ID: 1, Day: "Sunday", Role: "cook"},
			{ID: 2, Day: "Friday", Role: "barista"},
			{ID: 3, Day: "Saturday", Role: "waiter"},
		}
		if got := b.List(); !slices.Equal(got, want) {
			t.Errorf("after three adds List() is %+v; want %+v", got, want)
		}
	})
	t.Run("a shift without a day or a role is refused", func(t *testing.T) {
		b := board.New()
		if _, err := b.Add("", "barista"); err == nil {
			t.Error("Add(\"\", \"barista\") gave no error, but the day is empty")
		}
		if _, err := b.Add("Saturday", ""); err == nil {
			t.Error("Add(\"Saturday\", \"\") gave no error, but the role is empty")
		}
		if got := b.List(); len(got) != 0 {
			t.Errorf("the refused shifts are on the board anyway: %+v", got)
		}
	})
	t.Run("changing the list you got doesn't change the board", func(t *testing.T) {
		b := board.New()
		b.Add("Saturday", "barista")
		mine := b.List()
		if len(mine) != 1 {
			t.Fatalf("after one add List() has %d shifts, want 1", len(mine))
		}
		mine[0].TakenBy = "nobody asked"
		if got := b.List()[0].TakenBy; got != "" {
			t.Errorf("a caller wrote %q into its own list, and the board now says it too; List must return a copy", got)
		}
	})
	t.Run("a hundred goroutines can add and list at once", func(t *testing.T) {
		b := board.New()
		var wg sync.WaitGroup
		for range 100 {
			wg.Go(func() {
				b.Add("Sunday", "cook")
				b.List()
			})
		}
		wg.Wait()
		ids := map[int]bool{}
		for _, s := range b.List() {
			ids[s.ID] = true
		}
		if n := len(b.List()); n != 100 || len(ids) != 100 {
			t.Errorf("100 goroutines each added a shift; the board has %d shifts and %d different ids, want 100 of both", n, len(ids))
		}
	})
}
