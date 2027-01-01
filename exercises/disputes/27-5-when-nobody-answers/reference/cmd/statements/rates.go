package main

import (
	"context"
	"errors"
	"time"

	"meridian/internal/statements"
	"meridian/internal/tax"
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
	gone  error // the tax service is away; set once, and not asked again in this run
}

func newRates(ask func(context.Context, string, time.Time) (int, error)) *rates {
	return &rates{ask: ask, known: map[question]statements.Rate{}}
}

// of returns the rate of a place on a day. It asks once for each place. When the service
// is away, everybody whose rate we know still gets a statement. For the others we don't
// ask again in this run: every question would cost 20 seconds to hear the same thing.
func (r *rates) of(ctx context.Context, place string, day time.Time) (statements.Rate, error) {
	q := question{place, day}
	if rate, ok := r.known[q]; ok {
		return rate, nil
	}
	if r.gone != nil {
		return 0, r.gone
	}
	n, err := r.ask(ctx, place, day)
	if errors.Is(err, tax.ErrUnavailable) {
		r.gone = err
	}
	if err != nil {
		return 0, err
	}
	r.known[q] = statements.Rate(n)
	return r.known[q], nil
}
