package top

import "slices"

// Top returns up to three of the largest payments, biggest first.
func Top(payments []int) []int {
	// TODO: work on a copy, sort from high to low, and return at most three.
	slices.Sort(payments)
	return payments
}
