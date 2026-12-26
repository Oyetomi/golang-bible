package postage

// Postage returns the price in cents. ok is false when the parcel can't be sent.
func Postage(grams int) (cents int, ok bool) {
	// TODO: reject what can't be sent, then the light parcel, then the rest.
	return 400, true
}
