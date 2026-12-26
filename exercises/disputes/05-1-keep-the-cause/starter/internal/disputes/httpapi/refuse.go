package httpapi

import (
	"errors"
	"log"
	"net/http"

	"meridian/api"
	"meridian/internal/disputes"
)

// refuse turns an error into an answer. It is the only place that knows which
// error gets which status and code.
func refuse(w http.ResponseWriter, err error) {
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
		// Our own trouble. The text can hold table names or addresses, so it goes
		// to our log and not to the client.
		log.Printf("disputes: %v", err)
		err = errors.New("something went wrong on our side")
	}
	writeJSON(w, status, api.Error{Code: code, Message: err.Error()})
}
