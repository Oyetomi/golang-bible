package recent

// Recent returns the last n items, or all of them when there are fewer.
func Recent(items []int, n int) []int {
	return items[max(0, len(items)-n):]
}
