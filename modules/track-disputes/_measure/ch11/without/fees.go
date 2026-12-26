package main

const lostFee = 1500 // $15 for a dispute that the merchant has lost

func fees(all []Notice) string {
	var sum int64
	for _, n := range all {
		if n.St == "CLOSED" && n.Decision == "ISS" {
			sum += lostFee
		}
	}
	return money(sum)
}
