package numbers

// Numbers returns a function that counts up from 1.
func Numbers() func() int {
	n := 0
	return func() int {
		n++
		return n
	}
}
