package largest

// Largest returns the largest of one or more amounts.
func Largest(amounts ...int) int {
	// TODO: change the signature so that Largest() does not compile.
	largest := 0
	for _, a := range amounts {
		if a > largest {
			largest = a
		}
	}
	return largest
}
