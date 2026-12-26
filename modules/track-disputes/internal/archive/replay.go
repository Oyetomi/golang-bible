package archive

import (
	"context"
	"fmt"
	"iter"
	"time"

	"meridian/internal/messaging"
)

// Replay hands old events to one handler, in their order and at most so many each second.
// The events don't go through the broker, so nobody else hears them again. At the first
// one that the handler can't deal with, Replay stops and says which. It returns how many
// are done.
func Replay(ctx context.Context, events iter.Seq2[Record, error], perSecond int, handle messaging.Handler) (int, error) {
	turn := time.NewTicker(time.Second / time.Duration(max(perSecond, 1)))
	defer turn.Stop()
	done := 0
	for r, err := range events {
		if err != nil {
			return done, err
		}
		m := r.Message()
		if err := handle(messaging.Follow(ctx, m), m); err != nil {
			return done, fmt.Errorf("%s %s of %s: %w", r.Subject, r.ID, r.Time.Format(time.DateTime), err)
		}
		done++
		select {
		case <-turn.C:
		case <-ctx.Done():
			return done, ctx.Err()
		}
	}
	return done, nil
}

// Silent is the Publisher for a handler that is given old events. It refuses to publish:
// what followed from these events has happened long ago.
type Silent struct{}

// Publish implements messaging.Publisher.
func (Silent) Publish(_ context.Context, m messaging.Message) error {
	return messaging.Permanent(fmt.Errorf("%s: nothing is published during a replay", m.Subject))
}
