package main

import "meridian/internal/network"

// report counts what became of the disputes, by reason.
func report(all []network.News) map[string]int {
	reason := map[string]string{}
	count := map[string]int{}
	for _, news := range all {
		switch n := news.(type) {
		case network.Opened:
			reason[n.Case] = n.Reason
		case network.Decided:
			if n.Won {
				count[reason[n.Case]+" won"]++
			} else {
				count[reason[n.Case]+" lost"]++
			}
		case network.Withdrawn:
			count[reason[n.Case]+" withdrawn"]++
		}
	}
	return count
}
