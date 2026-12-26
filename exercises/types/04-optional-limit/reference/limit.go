package limit

const standardCents = 100_000

// Custom returns a pointer to a limit chosen by the customer.
func Custom(cents int) *int {
	return new(cents)
}

// Limit returns the customer's own limit, or the standard one if custom is nil.
func Limit(custom *int) int {
	if custom == nil {
		return standardCents
	}
	return *custom
}
