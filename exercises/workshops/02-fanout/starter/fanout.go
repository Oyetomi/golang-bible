package fanout

import "context"

// A Vendor sells the product. Fetch asks for its price in cents and stops early
// when ctx is cancelled.
type Vendor struct {
	Name  string
	Fetch func(ctx context.Context) (int, error)
}

// A Quote is one vendor's answer.
type Quote struct {
	Name  string
	Cents int
}

// Collect asks every vendor at the same time and returns the quotes in the
// order of vendors. No request is still running when it returns.
func Collect(ctx context.Context, vendors []Vendor) ([]Quote, error) {
	quotes := make([]Quote, 0, len(vendors))
	for _, vendor := range vendors {
		// TODO: ask them all at once, report errors, and stop when ctx says so.
		cents, _ := vendor.Fetch(ctx)
		quotes = append(quotes, Quote{vendor.Name, cents})
	}
	return quotes, nil
}
