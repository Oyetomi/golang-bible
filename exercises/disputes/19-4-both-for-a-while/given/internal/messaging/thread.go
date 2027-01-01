package messaging

import (
	"context"
	"net/http"
	"time"
	"uuid"
)

// CorrelationHeader tells a caller which id to name when something went wrong.
const CorrelationHeader = "X-Correlation-Id"

// A thread says where work comes from. It travels in the context, because every
// function on the way gets one already.
type thread struct {
	correlation string    // what one request set off, however long the chain gets
	cause       string    // the message that is being handled now
	at          time.Time // when that happened which it tells about
}

type threadKey struct{}

func threadIn(ctx context.Context) thread {
	t, _ := ctx.Value(threadKey{}).(thread)
	return t
}

// Correlation returns the correlation id in ctx, for a log line. It's empty when
// there is none.
func Correlation(ctx context.Context) string { return threadIn(ctx).correlation }

// MessageID returns the ID of the message that is being handled now. It's empty when
// nothing is, for example during a request.
func MessageID(ctx context.Context) string { return threadIn(ctx).cause }

// MessageTime returns when that happened which the message being handled tells about.
func MessageTime(ctx context.Context) time.Time { return threadIn(ctx).at }

// Follow returns a context for handling m. Messages made with it continue m's
// thread and name m as their cause.
func Follow(ctx context.Context, m Message) context.Context {
	return context.WithValue(ctx, threadKey{}, thread{correlation: m.CorrelationID, cause: m.ID, at: m.Time})
}

// Correlate begins a thread for each request. It makes the id itself: one that a
// stranger sends could be anything, and would end up in all our logs.
func Correlate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.New().String()
		w.Header().Set(CorrelationHeader, id)
		ctx := context.WithValue(r.Context(), threadKey{}, thread{correlation: id})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
