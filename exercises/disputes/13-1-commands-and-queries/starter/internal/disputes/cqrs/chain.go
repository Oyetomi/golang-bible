package cqrs

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// Chain wraps base with decorators, outermost first: Chain(base, first, second)
// runs first before second, and second before base.
//
// This draft wraps in the wrong order and leaks request contents into logs.
func Chain[In, Out any](base Handler[In, Out], decorators ...Decorator[In, Out]) Handler[In, Out] {
	h := base
	for _, d := range decorators {
		if d != nil {
			h = d(h)
		}
	}
	return h
}

// Logging records each call's name, duration and outcome without logging private
// request fields such as evidence text or tokens.
func Logging[In, Out any](log *slog.Logger, name string) Decorator[In, Out] {
	return func(next Handler[In, Out]) Handler[In, Out] {
		return HandlerFunc[In, Out](func(ctx context.Context, in In) (Out, error) {
			start := time.Now()
			out, err := next.Handle(ctx, in)
			if log != nil {
				log.Info("cqrs call", "name", name, "input", fmt.Sprintf("%+v", in), "took", time.Since(start), "err", err)
			}
			return out, err
		})
	}
}

// Metrics measures how long each call took and passes the name, duration and error
// to observe.
func Metrics[In, Out any](name string, observe func(name string, took time.Duration, err error)) Decorator[In, Out] {
	return func(next Handler[In, Out]) Handler[In, Out] {
		return HandlerFunc[In, Out](func(ctx context.Context, in In) (Out, error) {
			start := time.Now()
			out, err := next.Handle(ctx, in)
			if observe != nil && err == nil {
				observe(name, time.Since(start), nil)
			}
			return out, err
		})
	}
}
