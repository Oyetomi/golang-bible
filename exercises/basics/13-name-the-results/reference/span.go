package span

// Range returns the lowest and the highest of three prices.
func Range(a, b, c int) (lowest, highest int) {
	return min(a, b, c), max(a, b, c)
}
