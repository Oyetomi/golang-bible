package price

// Final returns what a customer pays, in cents. Members get 10% off.
func Final(listCents int, member bool) int {
	price := listCents
	if member {
		price := listCents - listCents/10
		if price < 0 {
			price = 0
		}
	}
	return price
}
