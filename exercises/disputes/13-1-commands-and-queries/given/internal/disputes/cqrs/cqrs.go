// Package cqrs separates commands (requests to change state) from queries
// (questions that only read state), and wraps both with generic decorators.
package cqrs

import "context"

// A Handler runs one command or one query. Commands return the new state or a
// refusal; queries read without changing anything.
type Handler[In, Out any] interface {
	Handle(ctx context.Context, in In) (Out, error)
}

// HandlerFunc adapts a plain function to a Handler.
type HandlerFunc[In, Out any] func(ctx context.Context, in In) (Out, error)

// Handle implements Handler.
func (f HandlerFunc[In, Out]) Handle(ctx context.Context, in In) (Out, error) {
	return f(ctx, in)
}

// A Decorator wraps a Handler with cross-cutting work such as logging, timing
// or retries, without touching the rules inside.
type Decorator[In, Out any] func(Handler[In, Out]) Handler[In, Out]
