package messaging

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
)

// ErrFull means that a listener has no room for another message. It never gets
// the one that Publish was called with.
var ErrFull = errors.New("the queue is full")

// A Bus carries messages inside one program. Each listener has a queue and a
// goroutine of its own, so a slow one holds up nobody. What is still in the queues
// is gone when the program dies.
type Bus struct {
	size int // room in each queue

	mu         sync.RWMutex // guards listeners
	listeners  []*listener
	unfinished sync.WaitGroup // messages in a queue or with a handler
}

type listener struct {
	name     string
	subjects []string
	queue    chan Message
}

// NewBus returns a bus with room for size messages in front of each listener.
func NewBus(size int) *Bus { return &Bus{size: size} }

// Subscribe starts a listener. See Subscriber.
func (b *Bus) Subscribe(_ context.Context, name string, subjects []string, handle Handler) error {
	l := &listener{name: name, subjects: subjects, queue: make(chan Message, b.size)}
	b.mu.Lock()
	b.listeners = append(b.listeners, l)
	b.mu.Unlock()
	go func() {
		for m := range l.queue {
			// The publisher has long moved on, so an error can only go to the log.
			if err := handle(Follow(context.Background(), m), m); err != nil {
				log.Printf("messaging: %s failed on %s %s: %v", name, m.Subject, m.ID, err)
			}
			b.unfinished.Done()
		}
	}()
	return nil
}

// SubscribeInOrder is Subscribe. A listener on a bus has one goroutine, and gets
// everything in the order it was published.
func (b *Bus) SubscribeInOrder(ctx context.Context, name string, subjects []string, handle Handler) error {
	return b.Subscribe(ctx, name, subjects, handle)
}

// Publish puts m in the queue of everybody who listens, and doesn't wait for
// them. A nil error means only that m is in memory.
func (b *Bus) Publish(_ context.Context, m Message) error {
	b.mu.RLock()
	listeners := b.listeners
	b.mu.RUnlock()
	var missed []error
	for _, l := range listeners {
		if !slices.Contains(l.subjects, m.Subject) {
			continue
		}
		b.unfinished.Add(1)
		select {
		case l.queue <- m:
		default:
			b.unfinished.Done()
			missed = append(missed, fmt.Errorf("%s missed %s %s: %w", l.name, m.Subject, m.ID, ErrFull))
		}
	}
	return errors.Join(missed...)
}

// Close waits until all messages are handled, and ends the listeners. Call it
// after the last Publish.
func (b *Bus) Close() {
	b.unfinished.Wait()
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, l := range b.listeners {
		close(l.queue)
	}
	b.listeners = nil
}
