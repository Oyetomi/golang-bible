package messaging

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"time"
)

// A Middleware puts a layer around a handler. What it returns is a handler again, so
// layers can go around layers.
type Middleware func(next Handler) Handler

// Wrap puts layers around handle. The first is the outermost: it sees the message
// first and the result last.
func Wrap(handle Handler, layers ...Middleware) Handler {
	for _, layer := range slices.Backward(layers) {
		handle = layer(handle)
	}
	return handle
}

// Logging writes one line about each turn. The correlation id is in it, so one search
// finds everything that belongs to the same request.
func Logging(log *slog.Logger) Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, m Message) error {
			start := time.Now()
			err := next(ctx, m)
			line := log.With("subject", m.Subject, "id", m.ID, "correlation", m.CorrelationID, "took", time.Since(start))
			if err == nil {
				line.Info("message handled")
				return nil
			}
			if p, ok := errors.AsType[*Panic](err); ok {
				line = line.With("stack", string(p.Stack))
			}
			line.Warn("message failed", "err", err)
			return err
		}
	}
}

// Counting tells count how long each turn took and how it ended.
func Counting(count func(m Message, took time.Duration, err error)) Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, m Message) error {
			start := time.Now()
			err := next(ctx, m)
			count(m, time.Since(start), err)
			return err
		}
	}
}

// TimeLimit ends the context of the work after d. It can't do more than that. Go has
// no way to stop a function from outside, so a handler has to hand ctx to everything
// that it waits for.
func TimeLimit(d time.Duration) Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, m Message) error {
			ctx, cancel := context.WithTimeout(ctx, d)
			defer cancel()
			return next(ctx, m)
		}
	}
}

// A Panic is the error that Recovery makes out of a panic.
type Panic struct {
	Value any    // what the handler panicked with
	Stack []byte // where it happened
}

func (p *Panic) Error() string { return fmt.Sprintf("the handler panicked: %v", p.Value) }

// Recovery turns a panic into an error. Without it, one message that hits a bug ends
// the program, and it does so again after each restart.
func Recovery(next Handler) Handler {
	return func(ctx context.Context, m Message) (err error) {
		defer func() {
			if v := recover(); v != nil {
				err = &Panic{Value: v, Stack: debug.Stack()}
			}
		}()
		return next(ctx, m)
	}
}
