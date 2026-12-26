package httpapi

import (
	"crypto/rand"
	"errors"
	"net/http"

	"meridian/api"
	"meridian/internal/disputes"
)

// Some requests fail before the rules are asked at all. Only the web layer knows
// these two kinds.
const (
	kindUnauthenticated disputes.Kind = "unauthenticated" // we don't know who is asking
	kindUnreadable      disputes.Kind = "unreadable"      // we can't make sense of the body
)

// refuse answers a request that failed. Every failure comes through here, whatever
// it was, so this is also the one place that logs our own trouble.
func (s server) refuse(w http.ResponseWriter, r *http.Request, err error) {
	if e, ok := errors.AsType[*disputes.Error](err); ok && e.Kind == disputes.KindInvalid {
		writeJSON(w, http.StatusUnprocessableEntity, api.Error{
			Code: e.Code, Message: e.Text, Fields: fieldsToAPI(e.Fields),
		})
		return
	}
	status, code := http.StatusInternalServerError, "internal"
	switch {
	case errors.Is(err, errUnauthenticated):
		w.Header().Set("WWW-Authenticate", "Bearer") // HTTP wants a 401 to say how to get in
		status, code = http.StatusUnauthorized, "unauthenticated"
	case errors.Is(err, disputes.ErrNotAllowed):
		status, code = http.StatusForbidden, "not_allowed"
	case errors.Is(err, errBadJSON):
		status, code = http.StatusBadRequest, "bad_json"
	case errors.Is(err, disputes.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, disputes.ErrTooLate):
		status, code = http.StatusConflict, "too_late"
	case errors.Is(err, disputes.ErrAlreadySent):
		status, code = http.StatusConflict, "already_sent"
	case errors.Is(err, disputes.ErrAlreadyAccepted):
		status, code = http.StatusConflict, "already_accepted"
	default:
		// The error can hold table names or addresses, so it stays with us. The caller
		// gets a number to quote, and the same number is in our log.
		number := rand.Text()[:8]
		s.log.Error("a request failed", "number", number, "call", r.Method+" "+r.URL.Path, "err", err)
		err = errors.New("something went wrong on our side; if you ask us about it, name the number " + number)
	}
	writeJSON(w, status, api.Error{Code: code, Message: err.Error()})
}
