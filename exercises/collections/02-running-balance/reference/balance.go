package balance

// Running returns the balance after each change, starting from zero.
func Running(changes []int) []int {
	out := make([]int, 0, len(changes))
	total := 0
	for _, change := range changes {
		total += change
		out = append(out, total)
	}
	return out
}
