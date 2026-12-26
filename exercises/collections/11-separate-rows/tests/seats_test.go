package seats

import "testing"

func TestPlan(t *testing.T) {
	t.Run("the plan has the size you asked for", func(t *testing.T) {
		plan := New(3, 4)
		if len(plan) != 3 || len(plan[0]) != 4 {
			t.Errorf("New(3, 4) has %d rows of %d seats", len(plan), len(plan[0]))
		}
	})
	t.Run("the booked seat is taken", func(t *testing.T) {
		plan := New(3, 4)
		Book(plan, 0, 1)
		if !plan[0][1] {
			t.Error("row 0, seat 1 is still free after booking it")
		}
	})
	t.Run("other rows are not affected", func(t *testing.T) {
		plan := New(3, 4)
		Book(plan, 0, 1)
		for row := 1; row < 3; row++ {
			if plan[row][1] {
				t.Errorf("booking row 0 also took seat 1 in row %d", row)
			}
		}
	})
}
