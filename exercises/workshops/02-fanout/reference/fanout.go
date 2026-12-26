package fanout

import (
	"context"
	"sync"
)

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
func Collect(parent context.Context, vendors []Vendor) ([]Quote, error) {
	if err := parent.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	type result struct {
		index int
		cents int
		err   error
	}
	// Room for one result per worker, so no worker can get stuck sending.
	results := make(chan result, len(vendors))
	var workers sync.WaitGroup
	for i, vendor := range vendors {
		workers.Go(func() {
			cents, err := vendor.Fetch(ctx)
			results <- result{i, cents, err}
		})
	}
	// On the way out: ask the workers to stop, then wait until they have.
	defer workers.Wait()
	defer cancel()

	quotes := make([]Quote, len(vendors))
	for range vendors {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case r := <-results:
			if r.err != nil {
				return nil, r.err
			}
			quotes[r.index] = Quote{vendors[r.index].Name, r.cents}
		}
	}
	return quotes, nil
}
