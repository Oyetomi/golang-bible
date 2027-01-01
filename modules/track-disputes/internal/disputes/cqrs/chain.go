package cqrs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"meridian/internal/failure"
)

// Chain wraps base with decorators, outermost first: Chain(base, first, second)
// runs first before second, and second before base.
func Chain[In, Out any](base Handler[In, Out], decorators ...Decorator[In, Out]) Handler[In, Out] {
	h := base
	for i := len(decorators) - 1; i >= 0; i-- {
		if decorators[i] != nil {
			h = decorators[i](h)
		}
	}
	return h
}

// Logging records each call's name, duration and error kind/code. It never prints
// the command or query struct itself, so merchant evidence and tokens stay out of logs.
func Logging[In, Out any](log *slog.Logger, name string) Decorator[In, Out] {
	return func(next Handler[In, Out]) Handler[In, Out] {
		if log == nil {
			return next
		}
		return HandlerFunc[In, Out](func(ctx context.Context, in In) (Out, error) {
			start := time.Now()
			out, err := next.Handle(ctx, in)
			took := time.Since(start)
			if err == nil {
				log.Info("handled", "op", name, "took", took)
				return out, nil
			}
			kind := failure.KindOf(err)
			if e, ok := errors.AsType[*failure.Error](err); ok && kind != failure.KindBroken {
				if kind == failure.KindConflict {
					log.Warn("conflict", "op", name, "code", e.Code, "took", took, "err", err)
				} else {
					log.Info("refused", "op", name, "kind", kind, "code", e.Code, "took", took)
				}
				return out, err
			}
			log.Error("failed", "op", name, "took", took, "err", err)
			return out, err
		})
	}
}

// Metrics measures how long each call took and passes the name, duration and error
// to observe, whether the call succeeded or failed.
func Metrics[In, Out any](name string, observe func(name string, took time.Duration, err error)) Decorator[In, Out] {
	return func(next Handler[In, Out]) Handler[In, Out] {
		if observe == nil {
			return next
		}
		return HandlerFunc[In, Out](func(ctx context.Context, in In) (Out, error) {
			start := time.Now()
			out, err := next.Handle(ctx, in)
			observe(name, time.Since(start), err)
			return out, err
		})
	}
}
