// Package messaging carries news and requests between the parts of Meridian:
// inside one program with a Bus, or through NATS with a Broker.
package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"uuid"

	"meridian/internal/ops"
)

// An Event says that something has happened. Nobody can refuse it any more, and
// whoever publishes it doesn't know who listens. Its name is in the past tense,
// after the part of Meridian that it happened in: "disputes.dispute_opened".
type Event interface {
	EventName() string
	// About names the one thing that it happened to, such as "D-17". Listeners can
	// have messages about the same thing in order. Empty: nothing in particular.
	About() string
}

// A Command asks for something to be done. One part of Meridian does it, and it
// may refuse. Its name is an order, after the part that has to do the work:
// "network.pass_evidence_on".
type Command interface {
	CommandName() string
	About() string // as for an Event
}

// EventSubject is where messages about e travel. Listeners name it.
func EventSubject(e Event) string { return "event." + e.EventName() }

// CommandSubject is where messages that ask for c travel.
func CommandSubject(c Command) string { return "command." + c.CommandName() }

// A Message is an event or a command on its way. Data is the event or command
// itself. The other fields are for those who carry, sort or search messages and
// needn't know what is in them.
type Message struct {
	ID            string    // stays the same when the message is sent again
	Subject       string    // "event.disputes.dispute_opened"
	About         string    // "D-17", or empty
	Time          time.Time // when it happened, not when it was sent
	CorrelationID string    // the same in everything that one request set off
	CausationID   string    // the message that led to this one, or empty
	TraceParent   string    // W3C traceparent header carrying the active OpenTelemetry span
	Data          json.RawMessage
}

// NewEvent wraps e, which happened at the given time.
func NewEvent(ctx context.Context, e Event, at time.Time) (Message, error) {
	return newMessage(ctx, EventSubject(e), e.About(), e, at)
}

// NewCommand wraps c, which was given at the given time.
func NewCommand(ctx context.Context, c Command, at time.Time) (Message, error) {
	return newMessage(ctx, CommandSubject(c), c.About(), c, at)
}

func newMessage(ctx context.Context, subject, about string, content any, at time.Time) (Message, error) {
	data, err := json.Marshal(content)
	if err != nil {
		return Message{}, fmt.Errorf("%s: %w", subject, err)
	}
	m := Message{
		ID:          uuid.New().String(),
		Subject:     subject,
		About:       about,
		Time:        at.UTC(),
		TraceParent: ops.InjectTrace(ctx),
		Data:        data,
	}
	t := threadIn(ctx)
	m.CorrelationID, m.CausationID = t.correlation, t.cause
	if m.CorrelationID == "" {
		m.CorrelationID = m.ID // nobody asked for this, so a new thread begins here
	}
	return m, nil
}

// A Publisher passes a message on. A Bus promises less with a nil error than a
// Broker does, so read theirs.
type Publisher interface {
	Publish(ctx context.Context, m Message) error
}

// A Subscriber gives messages to handlers.
type Subscriber interface {
	// Subscribe hands every message on one of the subjects to handle, one at a
	// time, and returns at once. Name says who listens. Listeners with different
	// names each get every message.
	Subscribe(ctx context.Context, name string, subjects []string, handle Handler) error
}

// A Handler does the work for one message. An error means that it isn't done.
type Handler func(ctx context.Context, m Message) error
