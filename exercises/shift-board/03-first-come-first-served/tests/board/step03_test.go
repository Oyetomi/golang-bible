package board_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"shiftboard/board"
)

func TestTake(t *testing.T) {
	b := board.New()
	b.Add("Friday", "cook")
	b.Add("Saturday", "barista")
	t.Run("an empty name is refused", func(t *testing.T) {
		if _, err := b.Take(2, ""); err == nil {
			t.Error("Take(2, \"\") gave no error; an empty TakenBy means the shift is open, so nobody would have it")
		}
	})
	t.Run("the first to ask gets the shift", func(t *testing.T) {
		got, err := b.Take(2, "Ada")
		want := board.Shift{ID: 2, Day: "Saturday", Role: "barista", TakenBy: "Ada"}
		if got != want || err != nil {
			t.Errorf("Take(2, \"Ada\") = %+v, %v; want %+v and no error", got, err, want)
		}
		checkTakenBy(t, b, "Ada")
	})
	t.Run("the second to ask gets ErrTaken", func(t *testing.T) {
		if _, err := b.Take(2, "Ben"); !errors.Is(err, board.ErrTaken) {
			t.Errorf("Ada has shift 2, and Take(2, \"Ben\") gave the error %v, want ErrTaken", err)
		}
		checkTakenBy(t, b, "Ada")
	})
	t.Run("an id that isn't on the board gets ErrNotFound", func(t *testing.T) {
		if _, err := b.Take(3, "Ada"); !errors.Is(err, board.ErrNotFound) {
			t.Errorf("the board has shifts 1 and 2, and Take(3, \"Ada\") gave the error %v, want ErrNotFound", err)
		}
	})
	t.Run("when fifty people ask at once exactly one wins", func(t *testing.T) {
		// One round can go well by luck, so play many.
		b := board.New()
		for id := 1; id <= 300; id++ {
			b.Add("Sunday", "cook")
			winners := race(b, id)
			if len(winners) != 1 {
				t.Fatalf("fifty people asked for shift %d and %d of them were told it is theirs, want 1", id, len(winners))
			}
			if got := b.List()[id-1].TakenBy; got != winners[0] {
				t.Fatalf("shift %d was given to %s, but the board says %q", id, winners[0], got)
			}
		}
	})
}

// checkTakenBy looks at shift 2 on the board itself.
func checkTakenBy(t *testing.T, b *board.Board, want string) {
	t.Helper()
	if got := b.List()[1].TakenBy; got != want {
		t.Errorf("the board says that shift 2 is taken by %q, want %q", got, want)
	}
}

// race lets fifty people ask for one shift and returns the names that got it.
func race(b *board.Board, id int) (winners []string) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 50 {
		wg.Go(func() {
			name := fmt.Sprintf("person %d", i+1)
			<-start
			if _, err := b.Take(id, name); err == nil {
				mu.Lock()
				defer mu.Unlock()
				winners = append(winners, name)
			}
		})
	}
	close(start)
	wg.Wait()
	return winners
}
