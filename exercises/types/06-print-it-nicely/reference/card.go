package card

type Card struct {
	Number string
}

// String hides all but the last four digits. A number too short to hide is not
// shown at all.
func (c Card) String() string {
	if len(c.Number) <= 4 {
		return "card"
	}
	return "card ending " + c.Number[len(c.Number)-4:]
}
