package ops_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"meridian/internal/await"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/messaging/natstest"
	"meridian/internal/ops"
	"meridian/internal/outbox"
	"meridian/internal/pgtest"
)

func newMemoryTracer(t *testing.T) (*sdktrace.TracerProvider, *tracetest.InMemoryExporter) {
	t.Helper()
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	return tp, exp
}

func TestTraceBridgeAndSafeAttributes(t *testing.T) {
	t.Parallel()
	tp, exp := newMemoryTracer(t)

	if got := ops.InjectTrace(context.Background()); got != "" {
		t.Fatalf("InjectTrace without an active span returned %q; want empty string", got)
	}

	ctx, root := tp.Tracer(ops.TracerName).Start(context.Background(), "root")
	header := ops.InjectTrace(ctx)
	root.End()

	if !strings.HasPrefix(header, "00-") || strings.Count(header, "-") != 3 {
		t.Fatalf("InjectTrace returned %q; want a W3C traceparent like 00-<trace>-<span>-<flags>", header)
	}

	restored := ops.ExtractTrace(context.Background(), header)
	if got, want := ops.TraceID(restored), root.SpanContext().TraceID().String(); got != want {
		t.Fatalf("ExtractTrace gave trace ID %q; want %q so work after the outbox stays in one trace", got, want)
	}
	if got := ops.TraceID(ops.ExtractTrace(context.Background(), "not-a-traceparent")); got != "" {
		t.Errorf("garbage traceparent gave trace ID %q; want empty", got)
	}

	attrs := ops.SafeAttrs("D-17", "network", 2)
	got := map[string]string{}
	for _, a := range attrs {
		got[string(a.Key)] = a.Value.Emit()
	}
	if got["meridian.dispute_id"] != "D-17" || got["meridian.listener"] != "network" || got["meridian.attempt"] != "2" {
		t.Errorf("SafeAttrs returned %v; want dispute_id=D-17, listener=network, attempt=2", got)
	}

	// TraceMiddleware must keep span names low-cardinality and set X-Trace-Id.
	var seenID string
	h := ops.TraceMiddleware(tp)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenID = ops.TraceID(r.Context())
		w.WriteHeader(http.StatusInternalServerError)
	}))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/disputes/D-17/evidence", nil)
	h.ServeHTTP(rec, req)

	if rec.Header().Get(ops.TraceHeader) == "" || rec.Header().Get(ops.TraceHeader) != seenID {
		t.Errorf("X-Trace-Id header is %q, handler saw %q; want both equal and non-empty", rec.Header().Get(ops.TraceHeader), seenID)
	}
	spans := exp.GetSpans()
	var httpSpan *tracetest.SpanStub
	for i := range spans {
		if spans[i].Name == "POST /disputes/{id}/evidence" {
			httpSpan = &spans[i]
		}
	}
	if httpSpan == nil {
		t.Fatalf("expected low-cardinality span name 'POST /disputes/{id}/evidence'; got spans %v", spanNames(spans))
	}
	if httpSpan.Status.Code != codes.Error {
		t.Errorf("HTTP 500 span has status %v; want codes.Error", httpSpan.Status.Code)
	}
}

func TestDBTracerSpansAndNoSecrets(t *testing.T) {
	t.Parallel()
	tp, exp := newMemoryTracer(t)

	cfg, err := pgxpool.ParseConfig(pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = ops.NewDBTracer(tp)
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	const secretCard = "4242-secret-card-9999"
	ctx, root := tp.Tracer(ops.TracerName).Start(t.Context(), "db-check")
	var echoed string
	if err := pool.QueryRow(ctx, `SELECT $1::text`, secretCard).Scan(&echoed); err != nil {
		t.Fatal(err)
	}
	var missing int
	err = pool.QueryRow(ctx, `SELECT 1 WHERE false`).Scan(&missing)
	if err != pgx.ErrNoRows {
		t.Fatalf("want pgx.ErrNoRows, got %v", err)
	}
	var number int
	err = pool.QueryRow(ctx, `SELECT $1::int`, secretCard).Scan(&number)
	if err == nil || !strings.Contains(err.Error(), secretCard) {
		t.Fatalf("PostgreSQL should name the value that isn't a number; got %v", err)
	}
	root.End()

	spans := exp.GetSpans()
	dbSpans, failed := 0, 0
	for _, s := range spans {
		if !strings.HasPrefix(s.Name, "pgx ") {
			continue
		}
		dbSpans++
		if s.SpanContext.TraceID() != root.SpanContext().TraceID() {
			t.Errorf("DB span %q has trace %s; want parent trace %s", s.Name, s.SpanContext.TraceID(), root.SpanContext().TraceID())
		}
		if s.Status.Code == codes.Error {
			failed++
		}
		if strings.Contains(s.Status.Description, secretCard) {
			t.Errorf("DB span %q leaked %q in its status: %s", s.Name, secretCard, s.Status.Description)
		}
		for _, e := range s.Events {
			for _, a := range e.Attributes {
				if strings.Contains(a.Value.Emit(), secretCard) {
					t.Errorf("DB span %q leaked %q in the event %q", s.Name, secretCard, e.Name)
				}
			}
		}
		for _, a := range s.Attributes {
			if strings.Contains(a.Value.Emit(), secretCard) {
				t.Errorf("DB span %q leaked query argument %q in attribute %s", s.Name, secretCard, a.Key)
			}
		}
	}
	if dbSpans < 3 {
		t.Fatalf("expected at least 3 pgx DB spans; got %d (%v)", dbSpans, spanNames(spans))
	}
	if failed != 1 {
		t.Errorf("%d DB spans are marked as failed; want 1, the query that failed (a query without a row is normal)", failed)
	}
}

// TestOneTraceThroughOutboxAndBroker proves that one OpenTelemetry trace stays unbroken
// from HTTP -> PostgreSQL -> outbox row -> Forwarder -> NATS Broker -> consumer handler.
// If anyone drops traceparent from the outbox row, this test fails the build immediately.
func TestOneTraceThroughOutboxAndBroker(t *testing.T) {
	t.Parallel()
	tp, exp := newMemoryTracer(t)

	cfg, err := pgxpool.ParseConfig(pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = ops.NewDBTracer(tp)
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := outbox.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}

	broker, err := messaging.Connect(t.Context(), natstest.Start(t).URL, messaging.Options{
		TracerProvider: tp,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(broker.Close)

	done := make(chan string, 1)
	err = broker.Subscribe(t.Context(), "network-trace-test", []string{"command.network.pass_evidence_on"}, func(ctx context.Context, m messaging.Message) error {
		var one int
		if err := pool.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil {
			return err
		}
		done <- ops.TraceID(ctx)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Simulate an HTTP handler saving a command into the outbox inside a transaction.
	now := time.Date(2027, time.March, 5, 10, 0, 0, 0, time.UTC)
	var rootTraceID string
	h := ops.TraceMiddleware(tp)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rootTraceID = ops.TraceID(r.Context())
		m, err := messaging.NewCommand(r.Context(), contracts.PassEvidenceOn{DisputeID: "D-17"}, now)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if err := pgx.BeginFunc(r.Context(), pool, func(tx pgx.Tx) error {
			return outbox.Write(r.Context(), tx, "D-17", m)
		}); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/disputes/D-17/evidence", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP handler returned %d: %s", rec.Code, rec.Body.String())
	}

	// Forward outbox row from a brand-new context (the HTTP request is already over).
	fwd := outbox.NewForwarder(pool, broker, outbox.Options{TracerProvider: tp})
	left, err := fwd.Forward(t.Context())
	if err != nil || left != 1 {
		t.Fatalf("Forward returned left=%d err=%v; want 1, nil", left, err)
	}

	var handlerTraceID string
	await.NoError(t, 5*time.Second, func() error {
		select {
		case handlerTraceID = <-done:
			return nil
		default:
			return context.DeadlineExceeded
		}
	})
	if handlerTraceID != rootTraceID {
		t.Fatalf("consumer ran under trace %q, HTTP ran under %q; the trace broke at the outbox or broker boundary", handlerTraceID, rootTraceID)
	}

	// Wait until the consumer span itself has ended (right after handle returns).
	var spans tracetest.SpanStubs
	await.NoError(t, 5*time.Second, func() error {
		spans = exp.GetSpans()
		if findSpan(spans, "handle command.network.pass_evidence_on") == nil {
			return context.DeadlineExceeded
		}
		return nil
	})

	httpSpan := findSpan(spans, "POST /disputes/{id}/evidence")
	pubSpan := findSpan(spans, "publish command.network.pass_evidence_on")
	conSpan := findSpan(spans, "handle command.network.pass_evidence_on")
	if httpSpan == nil || pubSpan == nil || conSpan == nil {
		t.Fatalf("missing required spans; got %v", spanNames(spans))
	}
	wantTrace := httpSpan.SpanContext.TraceID()
	for _, s := range []*tracetest.SpanStub{pubSpan, conSpan} {
		if s.SpanContext.TraceID() != wantTrace {
			t.Errorf("span %q has trace %s; want %s (one unbroken trace)", s.Name, s.SpanContext.TraceID(), wantTrace)
		}
	}
	if pubSpan.Parent.SpanID() != httpSpan.SpanContext.SpanID() {
		t.Errorf("outbox publish span parent is %s; want HTTP span %s", pubSpan.Parent.SpanID(), httpSpan.SpanContext.SpanID())
	}
	if conSpan.Parent.SpanID() != pubSpan.SpanContext.SpanID() {
		t.Errorf("consumer span parent is %s; want publish span %s", conSpan.Parent.SpanID(), pubSpan.SpanContext.SpanID())
	}
	if conSpan.SpanKind != trace.SpanKindConsumer {
		t.Errorf("consumer span kind is %v; want SpanKindConsumer", conSpan.SpanKind)
	}
}

func findSpan(spans tracetest.SpanStubs, name string) *tracetest.SpanStub {
	for i := range spans {
		if spans[i].Name == name {
			return &spans[i]
		}
	}
	return nil
}

func spanNames(spans tracetest.SpanStubs) []string {
	out := make([]string, len(spans))
	for i, s := range spans {
		out[i] = s.Name
	}
	return out
}
