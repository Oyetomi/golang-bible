package outbox

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"

	"meridian/internal/messaging"
	"meridian/internal/ops"
)

// Options sets how a Forwarder works. The zero value is right for production.
type Options struct {
	Every          time.Duration        // between two looks, when nobody rings: 1 s
	RetryAfter     time.Duration        // the pause after the broker's first refusal: 1 s
	LongestPause   time.Duration        // each pause is twice the one before, up to this: 1 min
	Keep           time.Duration        // how long a message stays after it has left: 7 days
	Log            *slog.Logger         // for what goes wrong: slog.Default()
	TracerProvider trace.TracerProvider // optional OpenTelemetry provider; nil means no-op
}

// A Forwarder takes messages out of the outbox and gives them to a publisher. Every
// copy of the program can have one.
type Forwarder struct {
	pool   *pgxpool.Pool
	to     messaging.Publisher
	opts   Options
	tracer trace.Tracer
}

// NewForwarder returns a forwarder from the outbox in pool to a publisher.
func NewForwarder(pool *pgxpool.Pool, to messaging.Publisher, o Options) *Forwarder {
	o.Every = cmp.Or(o.Every, time.Second)
	o.RetryAfter = cmp.Or(o.RetryAfter, time.Second)
	o.LongestPause = cmp.Or(o.LongestPause, time.Minute)
	o.Keep = cmp.Or(o.Keep, 7*24*time.Hour)
	o.Log = cmp.Or(o.Log, slog.Default())
	return &Forwarder{pool: pool, to: to, opts: o, tracer: ops.Tracer(o.TracerProvider)}
}

const (
	batch = 100             // messages in one round, at most
	limit = 5 * time.Second // for publishing all of them
	loud  = 5               // refused so often, a message needs a person
)

// waiting is a message that hasn't left yet.
type waiting struct {
	position int64
	about    string
	refused  int
	messaging.Message
}

// Forward does one round: it takes messages, publishes them, and marks those that the
// publisher gave a receipt for. It returns how many have left. When the program dies
// between a receipt and the mark, that message leaves again in a later round.
func (f *Forwarder) Forward(ctx context.Context) (left int, err error) {
	// When ctx ends in the middle of a round, no more messages leave. But those that
	// have left still get their mark, so the database has a time limit of its own.
	marking, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*limit)
	defer cancel()
	err = pgx.BeginFunc(marking, f.pool, func(tx pgx.Tx) error {
		messages, err := take(marking, tx)
		if err != nil {
			return err
		}
		publishing, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		var sent []int64
		for _, m := range messages {
			err := f.publishOne(publishing, m)
			if err == nil {
				sent = append(sent, m.position)
			} else if ctx.Err() != nil {
				break // we're being stopped, and that's not the message's fault
			} else if err := f.refuse(marking, tx, m, err); err != nil {
				return err
			}
			if publishing.Err() != nil {
				break // no time left, so the others wait for the next round
			}
		}
		left = len(sent)
		_, err = tx.Exec(marking, `UPDATE outbox SET sent_at = clock_timestamp() WHERE position = ANY($1)`, sent)
		return err
	})
	if err != nil {
		return 0, err
	}
	return left, nil
}

// publishOne restores the trace context stored in the outbox row, starts a producer
// span for the publish call, and updates Message.TraceParent so downstream consumers
// become children of this forwarder span.
func (f *Forwarder) publishOne(ctx context.Context, m waiting) error {
	pubCtx := ops.ExtractTrace(ctx, m.TraceParent)
	pubCtx, span := f.tracer.Start(pubCtx, "publish "+m.Subject,
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(ops.SafeAttrs(m.about, "outbox", m.refused+1)...),
	)
	defer span.End()

	msg := m.Message
	if tp := ops.InjectTrace(pubCtx); tp != "" {
		msg.TraceParent = tp
	}
	err := f.to.Publish(pubCtx, msg)
	if err != nil {
		ops.MarkFailed(span, err)
	}
	return err
}

// take returns the oldest messages that can leave now, and locks them until tx ends.
// It doesn't wait for another forwarder: what that one has in hand is left out. Of
// several messages about the same thing only the first can leave, so that none
// overtakes another.
func take(ctx context.Context, tx pgx.Tx) ([]waiting, error) {
	rows, err := tx.Query(ctx, `
		SELECT position, about, refused, id, subject, happened_at, correlation_id, causation_id, data, traceparent
		FROM outbox AS m
		WHERE sent_at IS NULL AND next_try_at <= now()
			AND NOT EXISTS (
				SELECT FROM outbox AS earlier
				WHERE earlier.about = m.about AND earlier.position < m.position AND earlier.sent_at IS NULL)
		ORDER BY position
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, batch)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (w waiting, err error) {
		err = row.Scan(&w.position, &w.about, &w.refused, &w.ID, &w.Subject, &w.Time, &w.CorrelationID, &w.CausationID, &w.Data, &w.TraceParent)
		w.About = w.about // or the broker wouldn't know in which line it stands
		return w, err
	})
}

// refuse notes that m didn't get a receipt, and when to try again. There's no last try:
// m tells of a change that was kept, so somebody has to hear of it.
func (f *Forwarder) refuse(ctx context.Context, tx pgx.Tx, m waiting, cause error) error {
	refused := m.refused + 1
	pause := messaging.Pause(f.opts.RetryAfter, f.opts.LongestPause, refused)
	level := slog.LevelWarn
	if refused >= loud {
		level = slog.LevelError
	}
	f.opts.Log.Log(ctx, level, "message refused", "subject", m.Subject, "id", m.ID, "about", m.about, "times", refused, "again after", pause, "err", cause)
	_, err := tx.Exec(ctx, `
		UPDATE outbox SET refused = $2, last_error = $3, next_try_at = clock_timestamp() + $4::interval
		WHERE position = $1`, m.position, refused, cause.Error(), pause)
	return err
}
