package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"meridian/internal/disputes"
)

// maxBody is far more than any call here needs. Without a limit, one client
// could fill our memory.
const maxBody = 1 << 20 // 1 MiB

// errBadJSON means that the body can't be read as what the call expects.
var errBadJSON = &disputes.Error{Kind: kindUnreadable, Code: "bad_json", Text: "the body can't be read"}

// readJSON reads the one JSON object in the body. A name that isn't in the
// contract is an error: a typo such as "amout_cents" shouldn't silently leave the
// amount at 0.
func readJSON(w http.ResponseWriter, r *http.Request, into any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return badJSON(problem(err), err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return badJSON("there is more after the first JSON object", err)
	}
	return nil
}

func badJSON(problem string, cause error) error {
	e := *errBadJSON
	e.Text += ": " + problem
	return e.Because(cause)
}

// problem says in our own words why a body can't be read. The words of package
// json name the types in our Go code, so they are the cause and not the text.
func problem(err error) string {
	name, unknown := strings.CutPrefix(err.Error(), "json: unknown field ") // it has no type for this
	wrong, isValue := errors.AsType[*json.UnmarshalTypeError](err)
	_, tooLong := errors.AsType[*http.MaxBytesError](err)
	switch {
	case unknown:
		return "this call doesn't know the name " + name
	case isValue && wrong.Field != "":
		return fmt.Sprintf("%q can't have this value", wrong.Field)
	case isValue:
		return "it has to be a JSON object"
	case tooLong:
		return "it is longer than 1 MiB"
	case errors.Is(err, io.EOF):
		return "it is empty"
	}
	return "it isn't complete, valid JSON"
}

// writeJSON sends body with a status. The header has to come first: after
// WriteHeader it is too late to add one.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // this can only fail when the client is gone
}
