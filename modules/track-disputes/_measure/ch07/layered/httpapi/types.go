// Package httpapi puts the use cases on the web.
package httpapi

// Template is a template as callers send and receive it. The id in a request is
// ignored: the address says which template is meant.
type Template struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}
