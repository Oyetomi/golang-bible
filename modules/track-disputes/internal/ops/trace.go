package ops

import (
	"context"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// TracerName names Meridian's instrumentation scope in OpenTelemetry spans.
const TracerName = "meridian"

// TraceHeader is the HTTP response header carrying the active OpenTelemetry trace ID so
// a caller can quote it when something goes wrong.
const TraceHeader = "X-Trace-Id"

var w3c propagation.TraceContext

// Tracer returns Meridian's tracer from tp, or a no-op tracer when tp is nil.
func Tracer(tp trace.TracerProvider) trace.Tracer {
	if tp == nil {
		return noop.NewTracerProvider().Tracer(TracerName)
	}
	return tp.Tracer(TracerName)
}

// InjectTrace serializes the active span context from ctx as a W3C traceparent header
// value. It returns an empty string when ctx has no active span.
func InjectTrace(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	w3c.Inject(ctx, carrier)
	return carrier.Get("traceparent")
}

// ExtractTrace restores a remote W3C traceparent value onto ctx so spans started from the
// returned context continue the same trace across an outbox row or broker message.
// An empty or malformed traceparent leaves ctx unchanged.
func ExtractTrace(ctx context.Context, traceparent string) context.Context {
	if traceparent == "" {
		return ctx
	}
	carrier := propagation.MapCarrier{"traceparent": traceparent}
	return w3c.Extract(ctx, carrier)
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
// belong on a span, because trace backends are shared widely and retained for weeks.
func SafeAttrs(disputeID, listener string, attempt int) []attribute.KeyValue {
	attrs := make([]attribute.KeyValue, 0, 3)
	if disputeID != "" {
		attrs = append(attrs, attribute.String("meridian.dispute_id", disputeID))
	}
	if listener != "" {
		attrs = append(attrs, attribute.String("meridian.listener", listener))
	}
	if attempt > 0 {
		attrs = append(attrs, attribute.Int("meridian.attempt", attempt))
	}
	return attrs
}

// TraceMiddleware starts a server span for each HTTP request using tp, extracts any
// incoming W3C traceparent header, sets X-Trace-Id on the response, and marks 5xx
// responses as span errors.
func TraceMiddleware(tp trace.TracerProvider) func(http.Handler) http.Handler {
	tracer := Tracer(tp)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := w3c.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
			name := r.Method + " " + cleanPath(r.URL.Path)
			ctx, span := tracer.Start(ctx, name,
				trace.WithSpanKind(trace.SpanKindServer),
				trace.WithAttributes(
					attribute.String("http.request.method", r.Method),
					attribute.String("url.path", cleanPath(r.URL.Path)),
				),
			)
			defer span.End()

			if id := TraceID(ctx); id != "" {
				w.Header().Set(TraceHeader, id)
			}
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r.WithContext(ctx))

			span.SetAttributes(attribute.Int("http.response.status_code", rec.status))
			if rec.status >= http.StatusInternalServerError {
				span.SetStatus(codes.Error, http.StatusText(rec.status))
			}
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// cleanPath collapses dispute IDs in URL paths so span names stay low-cardinality.
func cleanPath(p string) string {
	parts := strings.Split(p, "/")
	for i := 1; i < len(parts); i++ {
		if parts[i-1] == "disputes" && strings.HasPrefix(parts[i], "D-") {
			parts[i] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}
