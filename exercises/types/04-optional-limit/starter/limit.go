package limit

const standardCents = 100_000

// Custom returns a pointer to a limit chosen by the customer.
func Custom(cents int) *int {
	// TODO: return the address of a new int holding cents.
	return nil
}

// Limit returns the customer's own limit, or the standard one if custom is nil.
func Limit(custom *int) int {
	// TODO: use the custom limit when there is one.
	return standardCents
}
