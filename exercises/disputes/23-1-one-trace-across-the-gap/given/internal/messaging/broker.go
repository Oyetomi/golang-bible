package messaging

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/otel/trace"

	"meridian/internal/ops"
)

// streams are what the broker keeps for us. Events stay for everybody who wants
// them, also for a listener that doesn't exist yet. A command is gone as soon as
// somebody has done it, and the broker allows only one listener for each. What a
// listener couldn't handle lies in DEAD until a person has dealt with it, and has no
// maximum age.
var streams = []jetstream.StreamConfig{
	{
		Name:      "EVENTS",
		Subjects:  []string{"event.>", "again.>"}, // again: sent back, for one listener
		Storage:   jetstream.FileStorage,
		Retention: jetstream.LimitsPolicy,
		MaxAge:    90 * 24 * time.Hour,
	},
	{
		Name:      "COMMANDS",
		Subjects:  []string{"command.>"},
		Storage:   jetstream.FileStorage,
		Retention: jetstream.WorkQueuePolicy,
	},
	{
		Name:      "DEAD",
		Subjects:  []string{"dead.>"},
		Storage:   jetstream.FileStorage,
		Retention: jetstream.LimitsPolicy,
	},
}

// Options sets how patient a Broker is. The zero value is right for production.
type Options struct {
	// AckWait is how long a handler may take. Then the broker thinks that it died,
	// and hands the message out again. 30 seconds when zero.
	AckWait time.Duration
	// RetryAfter is the pause after a message has failed once. Each pause after that is
	// twice as long, up to LongestPause. One second and ten minutes when zero.
	RetryAfter   time.Duration
	LongestPause time.Duration
	// Tries is how often a listener is given a message before it's put aside. 15 when
	// zero. With the pauses above, that takes about three quarters of an hour.
	Tries int
	// Log is for what goes wrong. slog.Default() when nil.
	Log *slog.Logger
	// TracerProvider records consumer spans when set. Nil means a no-op tracer.
	TracerProvider trace.TracerProvider
}

// inHand is how many messages a listener takes at once. The time to answer runs
// for all of them, also for those that still wait for their turn.
const inHand = 10

// A Broker carries messages through NATS JetStream. It can restart, and so can we,
// and messages are still there. They may come more than once.
type Broker struct {
	nc     *nats.Conn
	js     jetstream.JetStream
	opts   Options
	tracer trace.Tracer

	mu        sync.Mutex // guards taking
	taking    []jetstream.MessagesContext
	listeners sync.WaitGroup
}

// Connect connects to the broker at url and creates the streams that are missing.
func Connect(ctx context.Context, url string, o Options) (*Broker, error) {
	o.AckWait = cmp.Or(o.AckWait, 30*time.Second)
	o.RetryAfter = cmp.Or(o.RetryAfter, time.Second)
	o.LongestPause = cmp.Or(o.LongestPause, 10*time.Minute)
	o.Tries = cmp.Or(o.Tries, 15)
	o.Log = cmp.Or(o.Log, slog.Default())
	// By default the client gives up for good after 60 tries to reconnect.
	nc, err := nats.Connect(url, nats.Name("meridian"), nats.MaxReconnects(-1))
	if err != nil {
		return nil, fmt.Errorf("the broker doesn't answer: %w", err)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		return nil, err
	}
	for _, s := range streams {
		if _, err := js.CreateOrUpdateStream(ctx, s); err != nil {
			nc.Close()
			return nil, fmt.Errorf("stream %s: %w", s.Name, err)
		}
	}
	return &Broker{nc: nc, js: js, opts: o, tracer: ops.Tracer(o.TracerProvider)}, nil
}

// Publish sends m and waits for the broker's receipt. A nil error means that the
// message is in the stream. An error means that we don't know, so send the same
// message again: the broker keeps a second one with the same ID out for two
// minutes.
func (b *Broker) Publish(ctx context.Context, m Message) error {
	if m.TraceParent == "" {
		m.TraceParent = ops.InjectTrace(ctx)
	}
	if _, err := b.js.PublishMsg(ctx, toNATS(m)); err != nil {
		return fmt.Errorf("no receipt for %s %s: %w", m.Subject, m.ID, err)
	}
	return nil
}

// Subscribe starts a listener. See Subscriber. The broker remembers under name
// how far the listener has got. So a listener that comes back goes on where it
// stopped, and two with the same name share the work.
func (b *Broker) Subscribe(ctx context.Context, name string, subjects []string, handle Handler) error {
	stream, err := b.streamOf(ctx, name, subjects)
	if err != nil {
		return err
	}
	var filter []string
	for _, s := range subjects {
		filter = append(filter, s, s+".*") // in every partition, or in none
	}
	if stream == "EVENTS" {
		filter = append(filter, "again."+name+".>") // see SendBack
	}
	return b.take(ctx, stream, name, jetstream.ConsumerConfig{Durable: name, FilterSubjects: filter}, handle)
}

// streamOf returns the stream that has a listener's subjects.
func (b *Broker) streamOf(ctx context.Context, name string, subjects []string) (string, error) {
	if len(subjects) == 0 {
		return "", fmt.Errorf("%s listens to nothing", name)
	}
	stream, err := b.js.StreamNameBySubject(ctx, subjects[0])
	if err != nil {
		return "", fmt.Errorf("no stream has %s: %w", subjects[0], err)
	}
	return stream, nil
}

// take makes the consumer that c describes, or finds it again, and gives what it hands
// out to handle, one message after the other. Name is the listener's.
func (b *Broker) take(ctx context.Context, stream, name string, c jetstream.ConsumerConfig, handle Handler) error {
	c.AckPolicy, c.AckWait = jetstream.AckExplicitPolicy, b.opts.AckWait
	consumer, err := b.js.CreateOrUpdateConsumer(ctx, stream, c)
	if err != nil {
		return fmt.Errorf("%s can't listen to %v: %w", name, c.FilterSubjects, err)
	}
	hand := inHand
	if c.MaxAckPending == 1 {
		// Ask for a message only when the last one is finished. Otherwise a copy that
		// hangs has a request waiting, and catches the message that another one is to
		// take over.
		hand = 1
	}
	messages, err := consumer.Messages(jetstream.PullMaxMessages(hand), jetstream.WithMessagesErrOnMissingHeartbeat(false))
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.taking = append(b.taking, messages)
	b.mu.Unlock()
	b.listeners.Go(func() {
		for {
			// With one message in hand, nats.go v1.56.0 sometimes misses the moment to
			// ask for the next one, and then does so only after 30 seconds. A second
			// call makes it look again.
			msg, err := messages.Next(jetstream.NextMaxWait(100 * time.Millisecond))
			if errors.Is(err, nats.ErrTimeout) {
				msg, err = messages.Next()
			}
			if err != nil {
				if !errors.Is(err, jetstream.ErrMsgIteratorClosed) {
					b.opts.Log.Error("stopped listening", "listener", c.Durable, "err", err)
				}
				return
			}
			b.deliver(name, msg, handle)
		}
	})
	return nil
}

// deliver gives one message to handle, and then answers the broker: done, try again
// after a pause, or put aside.
func (b *Broker) deliver(name string, msg jetstream.Msg, handle Handler) {
	tries := 1
	if md, err := msg.Metadata(); err == nil {
		tries = int(md.NumDelivered)
	}
	m, err := fromNATS(msg)
	switch {
	case err != nil:
		// Nobody can read it, so there's nothing to handle.
	case tries > b.opts.Tries:
		// The last try gave no answer. Perhaps the message ends the program each time,
		// so it isn't handled again. Only the broker's count survives that.
		err = Permanent(fmt.Errorf("%d tries, and no answer after the last one", tries-1))
	default:
		baseCtx := ops.ExtractTrace(context.Background(), m.TraceParent)
		spanCtx, span := b.tracer.Start(baseCtx, "handle "+m.Subject,
			trace.WithSpanKind(trace.SpanKindConsumer),
			trace.WithAttributes(ops.SafeAttrs(m.About, name, tries)...),
		)
		err = handle(Follow(spanCtx, m), m)
		if err != nil {
			ops.MarkFailed(span, err)
		}
		span.End()
	}
	switch {
	case err == nil:
		err = msg.Ack()
	case ClassOf(err) == ClassTemporary && tries < b.opts.Tries:
		err = msg.NakWithDelay(Pause(b.opts.RetryAfter, b.opts.LongestPause, tries))
	default:
		err = b.putAside(name, msg, m, tries, err)
	}
	if err != nil {
		// The message comes again after AckWait, also when its work is done.
		b.opts.Log.Warn("no answer to the broker", "listener", name, "id", m.ID, "correlation", m.CorrelationID, "err", err)
	}
}

// putAside moves a message to DEAD, so that the line goes on without it. The order
// matters: the broker may forget the message only when the letter has a receipt.
func (b *Broker) putAside(name string, msg jetstream.Msg, m Message, tries int, cause error) error {
	log := b.opts.Log.With("listener", name, "subject", m.Subject, "id", m.ID, "correlation", m.CorrelationID)
	receipt, err := b.js.PublishMsg(context.Background(), toLetter(name, msg, tries, cause)) // waits 5 seconds at most
	if err != nil {
		log.Error("message can't be put aside, so it comes again", "why", cause, "err", err)
		return msg.NakWithDelay(Pause(b.opts.RetryAfter, b.opts.LongestPause, tries))
	}
	log.Error("message put aside", "letter", receipt.Sequence, "tries", tries, "class", ClassOf(cause), "why", cause)
	return msg.Term()
}

// Close lets every listener finish what it has in hand, and disconnects.
func (b *Broker) Close() {
	b.mu.Lock()
	for _, messages := range b.taking {
		messages.Drain()
	}
	b.mu.Unlock()
	b.listeners.Wait()
	b.nc.Close()
}

// The names of our headers. The message's ID has a name that JetStream knows.
const (
	aboutHeader       = "Meridian-About"
	timeHeader        = "Meridian-Time"
	correlationHeader = "Meridian-Correlation-Id"
	causationHeader   = "Meridian-Causation-Id"
	traceParentHeader = "traceparent"
)

func toNATS(m Message) *nats.Msg {
	msg := nats.NewMsg(inPartition(m.Subject, m.About))
	msg.Data = m.Data
	msg.Header.Set(jetstream.MsgIDHeader, m.ID)
	msg.Header.Set(aboutHeader, m.About)
	msg.Header.Set(timeHeader, m.Time.Format(time.RFC3339Nano))
	msg.Header.Set(correlationHeader, m.CorrelationID)
	msg.Header.Set(causationHeader, m.CausationID)
	if m.TraceParent != "" {
		msg.Header.Set(traceParentHeader, m.TraceParent)
	}
	return msg
}

func fromNATS(msg jetstream.Msg) (Message, error) {
	h := msg.Headers()
	m := Message{
		ID:            cmp.Or(h.Get(idHeader), h.Get(jetstream.MsgIDHeader)),
		Subject:       ownSubject(msg.Subject()),
		About:         h.Get(aboutHeader),
		CorrelationID: h.Get(correlationHeader),
		CausationID:   h.Get(causationHeader),
		TraceParent:   h.Get(traceParentHeader),
		Data:          msg.Data(),
	}
	at, err := time.Parse(time.RFC3339Nano, h.Get(timeHeader))
	if err != nil {
		return m, Malformed(fmt.Errorf("its time can't be read: %w", err))
	}
	m.Time = at
	return m, nil
}
