package httpapi

import (
	"crypto/rand"
	"errors"
	"net/http"

	"go.opentelemetry.io/otel/trace"

	"meridian/api"
	"meridian/internal/disputes"
)

// Some requests fail before the rules are asked at all. Only the web layer knows
// these two kinds.
const (
	kindUnauthenticated disputes.Kind = "unauthenticated" // we don't know who is asking
	kindUnreadable      disputes.Kind = "unreadable"      // we can't make sense of the body
)

// statuses is the only place that knows which HTTP status a kind of failure gets.
// A kind that isn't in here is our own trouble. So a new kind that somebody forgets
// to add can't show callers anything by mistake.
var statuses = map[disputes.Kind]int{
	kindUnreadable:         http.StatusBadRequest,
	kindUnauthenticated:    http.StatusUnauthorized,
	disputes.KindForbidden: http.StatusForbidden,
	disputes.KindNotFound:  http.StatusNotFound,
	disputes.KindRefused:   http.StatusConflict,
	disputes.KindConflict:  http.StatusConflict,
	disputes.KindInvalid:   http.StatusUnprocessableEntity,
}

// refuse answers a request that failed. Every failure comes through here, whatever
// it was, so this is also the one place that logs and counts them.
func (s server) refuse(w http.ResponseWriter, r *http.Request, err error) {
	kind, call := disputes.KindOf(err), r.Method+" "+r.URL.Path
	status, known := statuses[kind]
	if !known {
		if s.onRefuse != nil {
			s.onRefuse(disputes.KindBroken, "internal")
		}
		// The error can hold table names or addresses, so it stays with us. The caller
		// gets the active trace ID when traced (or a short random token) and the same
		// value is in our log.
		number := rand.Text()[:8]
		if sc := trace.SpanContextFromContext(r.Context()); sc.IsValid() {
			number = sc.TraceID().String()
		}
		s.log.Error("a request failed", "number", number, "call", call, "err", err)
		writeJSON(w, http.StatusInternalServerError, api.Error{
			Code: "internal", Message: "something went wrong on our side; if you ask us about it, name the number " + number,
		})
		return
	}
	if kind == disputes.KindConflict {
		// One of these is normal, and the caller tries again. A thousand of them are our
		// trouble, so each leaves a line with its cause.
		s.log.Warn("somebody else was in the way", "call", call, "err", err)
	}
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer") // HTTP wants a 401 to say how to get in
	}
	// Code, Text and Fields were written for callers. err.Error() was not: it also has
	// the cause, and whatever our own layers added on the way.
	e, _ := errors.AsType[*disputes.Error](err)
	if s.onRefuse != nil {
		s.onRefuse(kind, e.Code)
	}
	writeJSON(w, status, api.Error{Code: e.Code, Message: e.Text, Fields: fieldsToAPI(e.Fields)})
}
