package ops

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// DBTracer implements pgx.QueryTracer so every PostgreSQL query runs inside a child
// OpenTelemetry client span. It records only the SQL operation and target table name,
// never query arguments or literal values, so evidence text and merchant data never
// leak into trace storage.
type DBTracer struct {
	tracer trace.Tracer
}

// NewDBTracer returns a pgx.QueryTracer backed by tp (or a no-op tracer when tp is nil).
func NewDBTracer(tp trace.TracerProvider) *DBTracer {
	return &DBTracer{tracer: Tracer(tp)}
}

var _ pgx.QueryTracer = (*DBTracer)(nil)

// TraceQueryStart starts a client span for the SQL statement about to run.
func (t *DBTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	op, summary := sqlSummary(data.SQL)
	ctx, _ = t.tracer.Start(ctx, "pgx "+summary,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system.name", "postgresql"),
			attribute.String("db.operation.name", op),
			attribute.String("db.query.summary", summary),
		),
	)
	return ctx
}

// TraceQueryEnd finishes the active query span and marks it when the query failed.
// pgx.ErrNoRows is a normal lookup result, not a database failure.
func (t *DBTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	span := trace.SpanFromContext(ctx)
	if !span.IsRecording() {
		return
	}
	if data.Err != nil && !errors.Is(data.Err, pgx.ErrNoRows) {
		MarkFailed(span, data.Err)
	}
	span.End()
}

// sqlSummary pulls out the SQL verb and, when plain, the first table name without
// touching parameters or string literals.
func sqlSummary(query string) (op, summary string) {
	fields := strings.Fields(query)
	if len(fields) == 0 {
		return "QUERY", "QUERY"
	}
	op = strings.ToUpper(fields[0])
	switch op {
	case "INSERT":
		if table := wordAfter(fields, "INTO"); table != "" {
			return op, op + " " + table
		}
	case "UPDATE":
		if len(fields) > 1 {
			return op, op + " " + cleanIdent(fields[1])
		}
	case "DELETE", "SELECT":
		if table := wordAfter(fields, "FROM"); table != "" {
			return op, op + " " + table
		}
	}
	return op, op
}

func wordAfter(fields []string, keyword string) string {
	for i := 0; i < len(fields)-1; i++ {
		if strings.EqualFold(fields[i], keyword) {
			return cleanIdent(fields[i+1])
		}
	}
	return ""
}

func cleanIdent(raw string) string {
	raw = strings.Trim(raw, `"'(),;`)
	if raw == "" || strings.HasPrefix(raw, "(") {
		return ""
	}
	return raw
}
