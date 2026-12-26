package ledger

import "testing"

func TestFirstRefused(t *testing.T) {
	cases := []struct {
		name     string
		balance  int
		payments []int
		want     int
	}{
		{"no payments means nothing is refused", 100, nil, -1},
		{"payments that fit exactly are fine", 900, []int{400, 500}, -1},
		{"the first payment can be the one", 100, []int{200, 50}, 0},
		{"earlier payments use up the balance", 1000, []int{400, 500, 200}, 2},
		{"cancelled payments keep their position", 1000, []int{400, 0, 500, 200}, 3},
		{"a cancelled payment is never the refused one", 0, []int{0, 0, 1}, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FirstRefused(c.balance, c.payments); got != c.want {
				t.Errorf("FirstRefused(%d, %v) = %d, want %d", c.balance, c.payments, got, c.want)
			}
		})
	}
}
