// Package web reads and writes JSON the way chapter 1's service does. Both
// versions of the templates use it, so it counts for neither.
package web

import (
	"encoding/json"
	"net/http"
)

// A Field says what is wrong with one field of a request.
type Field struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Read decodes the body into v. If it can't, it answers 400 and returns false.
func Read(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		Refuse(w, http.StatusBadRequest, "bad_json", "the body can't be read")
		return false
	}
	return true
}

// Write answers with v as JSON.
func Write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the client went away; nobody is left to tell
}

// Refuse answers with a code for programs and a message for people.
func Refuse(w http.ResponseWriter, status int, code, message string, fields ...Field) {
	Write(w, status, struct {
		Code    string  `json:"code"`
		Message string  `json:"message"`
		Fields  []Field `json:"fields,omitempty"`
	}{code, message, fields})
}
