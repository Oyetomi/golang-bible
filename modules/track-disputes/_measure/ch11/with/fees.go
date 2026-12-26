package main

import "meridian/internal/network"

const lostFee = 1500 // $15 for a dispute that the merchant has lost

func fees(all []network.News) string {
	var sum int64
	for _, news := range all {
		if n, ok := news.(network.Decided); ok && !n.Won {
			sum += lostFee
		}
	}
	return money(sum)
}
