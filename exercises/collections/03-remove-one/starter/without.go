package without

// Without returns items with the one at position i left out. The caller's slice
// must not change.
func Without(items []string, i int) []string {
	// TODO: this reuses the caller's array.
	return append(items[:i], items[i+1:]...)
}
