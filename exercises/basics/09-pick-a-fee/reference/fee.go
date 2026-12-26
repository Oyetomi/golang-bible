package fee

// Fee returns the fee in cents. known is false for a method we don't support.
func Fee(method string) (cents int, known bool) {
	switch method {
	case "card":
		return 30, true
	case "bank", "wallet":
		return 10, true
	case "internal":
		return 0, true
	default:
		return 0, false
	}
}
