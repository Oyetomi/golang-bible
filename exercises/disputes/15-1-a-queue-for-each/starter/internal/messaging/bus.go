package messaging

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// ErrFull means that a listener has no room for another message. It never gets
// the one that Publish was called with.
var ErrFull = errors.New("the queue is full")

// A Bus carries messages inside one program.
type Bus struct {
	size      int // room in each queue, once there are queues
	listeners []*listener
}

type listener struct {
	name     string
	subjects []string
	handle   Handler
}

// NewBus returns a bus with room for size messages in front of each listener.
func NewBus(size int) *Bus { return &Bus{size: size} }

// Subscribe adds a listener. See Subscriber.
func (b *Bus) Subscribe(_ context.Context, name string, subjects []string, handle Handler) error {
	b.listeners = append(b.listeners, &listener{name: name, subjects: subjects, handle: handle})
	return nil
}

// Publish calls everybody who listens, one after the other. So the publisher
// waits for all of them, and the first that fails ends it for the rest.
func (b *Bus) Publish(ctx context.Context, m Message) error {
	for _, l := range b.listeners {
		if !slices.Contains(l.subjects, m.Subject) {
			continue
		}
		if err := l.handle(ctx, m); err != nil {
			return fmt.Errorf("%s failed on %s %s: %w", l.name, m.Subject, m.ID, err)
		}
	}
	return nil
}

// Close waits until all messages are handled, and ends the listeners. Call it
// after the last Publish.
func (b *Bus) Close() {}
