package messaging

import (
	"context"
	"net/http"
	"uuid"
)

// CorrelationHeader tells a caller which id to name when something went wrong.
const CorrelationHeader = "X-Correlation-Id"

// A thread says where work comes from. It travels in the context, because every
// function on the way gets one already.
type thread struct {
	correlation string // what one request set off, however long the chain gets
	cause       string // the message that is being handled now
}

type threadKey struct{}

func threadIn(ctx context.Context) thread {
	t, _ := ctx.Value(threadKey{}).(thread)
	return t
}

// Correlation returns the correlation id in ctx, for a log line. It's empty when
// there is none.
func Correlation(ctx context.Context) string { return threadIn(ctx).correlation }

// Follow returns a context for handling m. Nobody calls it yet, and it doesn't
// say anything about m.
func Follow(ctx context.Context, m Message) context.Context {
	return ctx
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
