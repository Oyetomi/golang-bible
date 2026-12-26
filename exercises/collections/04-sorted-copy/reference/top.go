package top

import (
	"cmp"
	"slices"
)

// Top returns up to three of the largest payments, biggest first.
func Top(payments []int) []int {
	sorted := slices.Clone(payments)
	slices.SortFunc(sorted, func(a, b int) int { return cmp.Compare(b, a) })
	return sorted[:min(3, len(sorted))]
}
