package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"meridian/internal/disputes"
)

// maxBody is far more than any call here needs. Without a limit, one client
// could fill our memory.
const maxBody = 1 << 20 // 1 MiB

// errBadJSON means that the body can't be read as what the call expects.
var errBadJSON = errors.New("the body can't be read")

// readJSON reads the one JSON object in the body. A name it doesn't know is an
// error: a typo such as "amout_cents" shouldn't silently leave the amount at 0.
func readJSON(w http.ResponseWriter, r *http.Request, into any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%w: %w", errBadJSON, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: there is more after the first JSON object", errBadJSON)
	}
	return nil
}

// apiError is the body of every refusal.
type apiError struct {
	Code    string                `json:"code"`    // for programs, so it never changes
	Message string                `json:"message"` // for people
	Fields  []disputes.FieldError `json:"fields,omitempty"`
}

// writeJSON sends body with a status. The header has to come first: after
// WriteHeader it is too late to add one.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // this can only fail when the client is gone
}
