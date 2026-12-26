package numbers

// Numbers returns a function that counts up from 1.
func Numbers() func() int {
	return func() int {
		// TODO: this starts again on every call.
		n := 0
		n++
		return n
	}
}
