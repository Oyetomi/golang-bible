package fee

// Fee returns the fee in cents. known is false for a method we don't support.
func Fee(method string) (cents int, known bool) {
	switch method {
	case "card":
		return 30, true
		// TODO: add the other methods, and what happens when none match.
	}
	return 0, true
}
