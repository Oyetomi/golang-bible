package ops

import (
	"context"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/trace"
)

// DBTracer implements pgx.QueryTracer so every PostgreSQL query runs inside a child
// OpenTelemetry client span without ever recording query arguments.
type DBTracer struct {
	tracer trace.Tracer
}

// NewDBTracer returns a pgx.QueryTracer backed by tp (or a no-op tracer when tp is nil).
func NewDBTracer(tp trace.TracerProvider) *DBTracer {
	return &DBTracer{tracer: Tracer(tp)}
}

var _ pgx.QueryTracer = (*DBTracer)(nil)

// TraceQueryStart starts a client span for the SQL statement about to run.
//
// TODO: start a SpanKindClient span named "pgx <op> <table>" with db.system.name,
// db.operation.name, and db.query.summary. Never attach data.Args.
func (t *DBTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return ctx
}

// TraceQueryEnd finishes the active query span and marks it when the query failed.
// pgx.ErrNoRows is a normal lookup result, not a database failure.
//
// TODO: end the span from ctx. Mark other errors with MarkFailed, which keeps their text
// out of the trace.
func (t *DBTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
}
