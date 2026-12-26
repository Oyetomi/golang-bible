// Package layered keeps evidence templates with every layer that the core has.
package layered

import (
	"net/http"

	"measure/layered/app"
	"measure/layered/httpapi"
	"measure/layered/memory"
)

// New returns a server with no templates.
func New() http.Handler {
	return httpapi.New(app.NewService(&memory.Repository{}))
}
