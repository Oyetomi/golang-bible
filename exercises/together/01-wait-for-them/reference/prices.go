package prices

import "sync"

// Prices looks up every item at the same time and keeps the original order.
func Prices(items []string, lookup func(string) int) []int {
	out := make([]int, len(items))
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Go(func() { out[i] = lookup(item) })
	}
	wg.Wait()
	return out
}
