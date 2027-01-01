package messaging

import (
	"context"
	"encoding/json"
	"fmt"
)

// HandleEvent wraps work so the listener receives a typed event E and never
// unpacks JSON bytes itself. Each delivery decodes into a fresh E so fields
// omitted in a later message never keep values from an earlier one.
func HandleEvent[E Event](work func(context.Context, E) error) Handler {
	return func(ctx context.Context, m Message) error {
		var e E
		if err := json.Unmarshal(m.Data, &e); err != nil {
			return fmt.Errorf("decode %s: %w", m.Subject, err)
		}
		return work(ctx, e)
	}
}

// HandleCommand wraps work so the listener receives a typed command C and never
// unpacks JSON bytes itself.
func HandleCommand[C Command](work func(context.Context, C) error) Handler {
	return func(ctx context.Context, m Message) error {
		var c C
		if err := json.Unmarshal(m.Data, &c); err != nil {
			return fmt.Errorf("decode %s: %w", m.Subject, err)
		}
		return work(ctx, c)
	}
}
