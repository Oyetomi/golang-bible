package seats

// New returns a plan with every seat free.
func New(rows, seatsPerRow int) [][]bool {
	plan := make([][]bool, rows)
	row := make([]bool, seatsPerRow)
	for i := range plan {
		plan[i] = row
	}
	return plan
}

// Book marks one seat as taken.
func Book(plan [][]bool, row, seat int) {
	plan[row][seat] = true
}
