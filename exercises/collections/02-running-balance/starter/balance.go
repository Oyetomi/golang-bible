package balance

// Running returns the balance after each change, starting from zero.
func Running(changes []int) []int {
	// TODO: add up as you go. This version has a surprise at the front.
	out := make([]int, len(changes))
	total := 0
	for _, change := range changes {
		total += change
		out = append(out, total)
	}
	return out
}
