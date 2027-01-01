package messaging

import (
	"context"
	"errors"
)

// HandleEvent wraps work so the listener receives a typed event E and never
// unpacks JSON bytes itself. Each delivery must decode into a fresh E so fields
// omitted in a later message never keep values from an earlier one.
func HandleEvent[E Event](work func(context.Context, E) error) Handler {
	return func(ctx context.Context, m Message) error {
		// TODO: decode m.Data into a fresh E, return an error on bad JSON, and call work.
		return errors.New("HandleEvent not implemented")
	}
}

// HandleCommand wraps work so the listener receives a typed command C and never
// unpacks JSON bytes itself.
func HandleCommand[C Command](work func(context.Context, C) error) Handler {
	return func(ctx context.Context, m Message) error {
		// TODO: decode m.Data into a fresh C, return an error on bad JSON, and call work.
		return errors.New("HandleCommand not implemented")
	}
}
