package without

import "slices"

// Without returns items with the one at position i left out. The caller's slice
// must not change.
func Without(items []string, i int) []string {
	return slices.Concat(items[:i], items[i+1:])
}
