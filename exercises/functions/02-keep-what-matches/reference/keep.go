package keep

// Keep returns the items for which want is true, in their original order.
func Keep[T any](items []T, want func(T) bool) []T {
	var kept []T
	for _, item := range items {
		if want(item) {
			kept = append(kept, item)
		}
	}
	return kept
}
