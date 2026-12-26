package largest

// Largest returns the largest of one or more amounts.
func Largest(first int, rest ...int) int {
	largest := first
	for _, a := range rest {
		if a > largest {
			largest = a
		}
	}
	return largest
}
