package seats

// New returns a plan with every seat free.
func New(rows, seatsPerRow int) [][]bool {
	plan := make([][]bool, rows)
	for i := range plan {
		plan[i] = make([]bool, seatsPerRow)
	}
	return plan
}

// Book marks one seat as taken.
func Book(plan [][]bool, row, seat int) {
	plan[row][seat] = true
}
