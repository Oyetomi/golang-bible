package ops

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// MarkFailed marks span as failed, with a short code instead of the error's text.
// PostgreSQL puts a value that it can't read into that text, and the value can be what
// a customer typed. The full text belongs in the log.
func MarkFailed(span trace.Span, err error) {
	span.SetStatus(codes.Error, errorCode(err))
}

func errorCode(err error) string {
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		return "PostgreSQL error " + pg.Code
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "out of time"
	case errors.Is(err, context.Canceled):
		return "canceled"
	}
	return "failed, see the log"
}
