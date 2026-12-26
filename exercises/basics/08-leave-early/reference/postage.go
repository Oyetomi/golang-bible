package postage

// Postage returns the price in cents. ok is false when the parcel can't be sent.
func Postage(grams int) (cents int, ok bool) {
	if grams <= 0 || grams > 20000 {
		return 0, false
	}
	if grams <= 1000 {
		return 400, true
	}
	started := (grams - 1000 + 999) / 1000
	return 400 + started*150, true
}
