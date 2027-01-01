package ops

import (
	"context"
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// TracerName names Meridian's instrumentation scope in OpenTelemetry spans.
const TracerName = "meridian"

// TraceHeader is the HTTP response header carrying the active OpenTelemetry trace ID so
// a caller can quote it when something goes wrong.
const TraceHeader = "X-Trace-Id"

// Tracer returns Meridian's tracer from tp, or a no-op tracer when tp is nil.
func Tracer(tp trace.TracerProvider) trace.Tracer {
	if tp == nil {
		return noop.NewTracerProvider().Tracer(TracerName)
	}
	return tp.Tracer(TracerName)
}

// InjectTrace serializes the active span context from ctx as a W3C traceparent header
// value. It returns an empty string when ctx has no active span.
//
// TODO: inject ctx with propagation.TraceContext into a propagation.MapCarrier and
// return the "traceparent" entry.
func InjectTrace(ctx context.Context) string {
	return ""
}

// ExtractTrace restores a remote W3C traceparent value onto ctx so spans started from the
// returned context continue the same trace across an outbox row or broker message.
// An empty or malformed traceparent leaves ctx unchanged.
//
// TODO: extract traceparent with propagation.TraceContext.
func ExtractTrace(ctx context.Context, traceparent string) context.Context {
	return ctx
}

// TraceID returns the 32-hex-character OpenTelemetry trace ID in ctx, or "" when no
// valid span is active.
func TraceID(ctx context.Context) string {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return ""
	}
	return sc.TraceID().String()
}

// SafeAttrs returns the operational span attributes Meridian allows on messaging and
// background spans. Card numbers, cardholder names, addresses and evidence text never
// belong on a span.
//
// TODO: include meridian.dispute_id, meridian.listener, and meridian.attempt when set.
func SafeAttrs(disputeID, listener string, attempt int) []attribute.KeyValue {
	return nil
}

// TraceMiddleware starts a server span for each HTTP request using tp, extracts any
// incoming W3C traceparent header, sets X-Trace-Id on the response, and marks 5xx
// responses as span errors.
//
// TODO: extract incoming traceparent, start a SpanKindServer span with a low-cardinality
// path name (collapsing /disputes/D-17/... to /disputes/{id}/...), set X-Trace-Id, and
// mark status >= 500 as codes.Error.
func TraceMiddleware(tp trace.TracerProvider) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return next
	}
}
