package main

import (
	"cmp"
	"slices"

	"meridian/internal/network"
)

// worklist returns the cases that still need evidence and until when, the most
// urgent first.
func worklist(all []network.News) []string {
	var open []network.Opened
	done := map[string]bool{}
	for _, news := range all {
		switch n := news.(type) {
		case network.Opened:
			open = append(open, n)
		case network.Confirmed:
			done[n.Case] = true
		case network.Decided:
			done[n.Case] = true
		case network.Withdrawn:
			done[n.Case] = true
		}
	}
	slices.SortFunc(open, func(a, b network.Opened) int {
		return cmp.Or(a.AnswerBy.Compare(b.AnswerBy), cmp.Compare(a.Case, b.Case))
	})
	var cases []string
	for _, n := range open {
		if !done[n.Case] {
			cases = append(cases, n.Case+" until "+n.AnswerBy.Format("2 Jan 15:04"))
		}
	}
	return cases
}
