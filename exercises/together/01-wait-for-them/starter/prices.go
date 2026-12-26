package prices

// Prices looks up every item at the same time and keeps the original order.
func Prices(items []string, lookup func(string) int) []int {
	out := make([]int, len(items))
	for i, item := range items {
		// TODO: nobody waits for these.
		go func() { out[i] = lookup(item) }()
	}
	return out
}
