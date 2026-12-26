package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// A Route brings the messages on one subject to one handler. On and Do make them.
type Route struct {
	subject string
	handle  Handler
}

// On returns the route for an event. The work gets the event as the Go type E and
// never sees bytes. E is the struct and not a pointer to it.
func On[E Event](work func(context.Context, E) error) Route {
	var e E // only for its name
	return Route{subject: EventSubject(e), handle: typed(work)}
}

// Do returns the route for a command. See On.
func Do[C Command](work func(context.Context, C) error) Route {
	var c C // only for its name
	return Route{subject: CommandSubject(c), handle: typed(work)}
}

// typed reads a message's bytes as a T and calls work with it.
func typed[T any](work func(context.Context, T) error) Handler {
	return func(ctx context.Context, m Message) error {
		var content T // a new one each time, or fields of the last message would stay in it
		if err := json.Unmarshal(m.Data, &content); err != nil {
			return Malformed(fmt.Errorf("the content isn't a %T: %w", content, err))
		}
		return work(ctx, content)
	}
}

// A Carrier brings the messages: a Bus or a Broker.
type Carrier interface {
	Subscriber
	Close()
}

// An OrderedCarrier can also keep the messages about one thing in order. A Bus and a
// Broker can.
type OrderedCarrier interface {
	Carrier
	SubscribeInOrder(ctx context.Context, name string, subjects []string, handle Handler) error
}

// A Router is the list of who listens to what. It puts the same layers around
// every handler, and starts and stops them together.
type Router struct {
	// Count is told how each turn with a message ended, for the numbers that chapter
	// 23 shows. Set it before Start, or leave it nil.
	Count func(listener string, m Message, took time.Duration, err error)

	carrier Carrier
	log     *slog.Logger
	entries []entry
	work    context.Context // ends when Stop can't wait any longer
	cancel  context.CancelFunc
}

type entry struct {
	name    string
	routes  []Route
	inOrder bool
}

// NewRouter returns a router with an empty list.
func NewRouter(carrier Carrier, log *slog.Logger) *Router {
	r := &Router{carrier: carrier, log: log}
	r.work, r.cancel = context.WithCancel(context.Background())
	return r
}

// Listen adds a line to the list: who listens, and to what. A listener hears events
// or takes commands, but not both. Nothing arrives before Start.
func (r *Router) Listen(name string, routes ...Route) {
	r.entries = append(r.entries, entry{name: name, routes: routes})
}

// ListenInOrder is Listen for work that has to be done in order for each dispute, or
// whatever its messages are about. It costs speed, and a failure holds others up.
func (r *Router) ListenInOrder(name string, routes ...Route) {
	r.entries = append(r.entries, entry{name: name, routes: routes, inOrder: true})
}

// Start starts all listeners. After an error, some of them may be working already,
// so call Stop.
func (r *Router) Start(ctx context.Context) error {
	names := map[string]bool{}
	for _, e := range r.entries {
		if names[e.name] {
			return fmt.Errorf("two listeners are called %s, so they would share the messages", e.name)
		}
		names[e.name] = true
		var subjects []string
		handlers := map[string]Handler{}
		for _, route := range e.routes {
			if handlers[route.subject] != nil {
				return fmt.Errorf("%s has two handlers for %s", e.name, route.subject)
			}
			handlers[route.subject] = route.handle
			subjects = append(subjects, route.subject)
		}
		// One subscription for the whole listener. The carrier hands out only what's
		// on one of the subjects, so there is always a handler.
		pick := func(ctx context.Context, m Message) error { return handlers[m.Subject](ctx, m) }
		handle := r.bound(Wrap(pick, r.layers(e.name)...))
		subscribe := r.carrier.Subscribe
		if e.inOrder {
			ordered, ok := r.carrier.(OrderedCarrier)
			if !ok {
				return fmt.Errorf("%s needs its messages in order, and a %T doesn't promise that", e.name, r.carrier)
			}
			subscribe = ordered.SubscribeInOrder
		}
		if err := subscribe(ctx, e.name, subjects, handle); err != nil {
			return err
		}
		r.log.Info("listening", "listener", e.name, "subjects", subjects, "in order", e.inOrder)
	}
	return nil
}

const (
	// turn is how long one message may keep the line waiting, with all its tries. A
	// listener has ten messages in hand and 30 seconds to answer for all of them.
	turn = 3 * time.Second
	// A failure that is over in a moment is worth two more tries right away.
	triesInHand = 3
	pauseInHand = 50 * time.Millisecond
)

// layers are around every handler. The first is the outermost.
func (r *Router) layers(name string) []Middleware {
	return []Middleware{
		Logging(r.log.With("listener", name)),
		Counting(func(m Message, took time.Duration, err error) {
			if r.Count != nil {
				r.Count(name, m, took, err)
			}
		}),
		TimeLimit(turn),
		Retry(triesInHand, pauseInHand),
		Recovery,
	}
}

// bound lets the work know when Stop can't wait any longer: then its context ends.
func (r *Router) bound(handle Handler) Handler {
	return func(ctx context.Context, m Message) error {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(r.work, cancel)
		defer stop()
		return handle(ctx, m)
	}
}

// Stop lets the listeners finish what they have in hand, and closes the carrier.
// When ctx ends before that, the work that is left is told to stop. Whatever isn't
// done then comes again, at least with a Broker.
func (r *Router) Stop(ctx context.Context) error {
	done := make(chan struct{})
	go func() { r.carrier.Close(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		r.cancel()
	}
	select {
	case <-done:
		return nil
	case <-time.After(time.Second):
		return errors.New("a handler doesn't listen to its context, so its message is left without an answer")
	}
}
