package main

import "meridian/internal/network"

// risk counts, for each merchant, how often goods didn't arrive.
func risk(all []network.News) map[string]int {
	count := map[string]int{}
	for _, news := range all {
		if n, ok := news.(network.Opened); ok && n.Reason == "goods_not_received" {
			count[string(n.MerchantID)]++
		}
	}
	return count
}
