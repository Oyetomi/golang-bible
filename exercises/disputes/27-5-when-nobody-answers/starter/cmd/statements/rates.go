package main

import (
	"context"
	"time"

	"meridian/internal/statements"
)

// A place and a day have one rate, however many merchants are there.
type question struct {
	place string
	day   time.Time
}

// rates remembers the tax rates of one run.
type rates struct {
	ask   func(ctx context.Context, place string, day time.Time) (int, error)
	known map[question]statements.Rate
}

func newRates(ask func(context.Context, string, time.Time) (int, error)) *rates {
	return &rates{ask: ask, known: map[question]statements.Rate{}}
}

// of returns the rate of a place on a day.
//
// TODO: this draft asks again for each merchant, also when the service has just let us
// wait for 20 seconds in vain. And when it gets no answer, it takes the rate of any
// other place, because "most of them are the same anyway".
func (r *rates) of(ctx context.Context, place string, day time.Time) (statements.Rate, error) {
	n, err := r.ask(ctx, place, day)
	if err != nil {
		for _, rate := range r.known {
			return rate, nil
		}
		return 0, err
	}
	r.known[question{place, day}] = statements.Rate(n)
	return statements.Rate(n), nil
}
