// Package plain keeps evidence templates as plain records: one type, one list,
// and one handler each to create, read, update and delete.
package plain

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"measure/web"
)

// A Template is a text that staff start from. Its gaps look like [delivered_on].
type Template struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

type templates struct {
	mu   sync.Mutex // guards the fields below
	list []Template // in the order they were added
	last int        // the number in the newest id
}

// New returns a server with no templates.
func New() http.Handler {
	t := &templates{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /templates", t.create)
	mux.HandleFunc("GET /templates", t.all)
	mux.HandleFunc("GET /templates/{id}", t.get)
	mux.HandleFunc("PUT /templates/{id}", t.change)
	mux.HandleFunc("DELETE /templates/{id}", t.remove)
	return mux
}

func (t *templates) create(w http.ResponseWriter, r *http.Request) {
	var in Template
	if !web.Read(w, r, &in) {
		return
	}
	if bad := check(in); len(bad) > 0 {
		invalid(w, bad)
		return
	}
	t.mu.Lock()
	t.last++
	in.ID = "T-" + strconv.Itoa(t.last)
	t.list = append(t.list, in)
	t.mu.Unlock()
	web.Write(w, http.StatusCreated, in)
}

func (t *templates) all(w http.ResponseWriter, _ *http.Request) {
	t.mu.Lock()
	list := append([]Template{}, t.list...) // an empty list is [], not null
	t.mu.Unlock()
	web.Write(w, http.StatusOK, list)
}

func (t *templates) get(w http.ResponseWriter, r *http.Request) {
	t.mu.Lock()
	i := t.find(r.PathValue("id"))
	var found Template
	if i >= 0 {
		found = t.list[i]
	}
	t.mu.Unlock()
	if i < 0 {
		notFound(w)
		return
	}
	web.Write(w, http.StatusOK, found)
}

func (t *templates) change(w http.ResponseWriter, r *http.Request) {
	var in Template
	if !web.Read(w, r, &in) {
		return
	}
	in.ID = r.PathValue("id")
	bad := check(in)
	t.mu.Lock()
	i := t.find(in.ID)
	if i >= 0 && len(bad) == 0 {
		t.list[i] = in
	}
	t.mu.Unlock()
	switch {
	case i < 0:
		notFound(w)
	case len(bad) > 0:
		invalid(w, bad)
	default:
		web.Write(w, http.StatusOK, in)
	}
}

func (t *templates) remove(w http.ResponseWriter, r *http.Request) {
	t.mu.Lock()
	i := t.find(r.PathValue("id"))
	if i >= 0 {
		t.list = slices.Delete(t.list, i, i+1)
	}
	t.mu.Unlock()
	if i < 0 {
		notFound(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// find returns the place of a template in the list, or -1. Hold mu.
func (t *templates) find(id string) int {
	return slices.IndexFunc(t.list, func(x Template) bool { return x.ID == id })
}

func notFound(w http.ResponseWriter) {
	web.Refuse(w, http.StatusNotFound, "not_found", "there is no template with this id")
}

func invalid(w http.ResponseWriter, bad []web.Field) {
	web.Refuse(w, http.StatusUnprocessableEntity, "validation_failed", "some fields are not valid", bad...)
}

var (
	gap       = regexp.MustCompile(`\[[^\]]*\]`)
	knownGaps = []string{"[merchant]", "[payment]", "[amount]", "[delivered_on]", "[address]", "[tracking_number]"}
)

func check(in Template) []web.Field {
	var bad []web.Field
	if strings.TrimSpace(in.Title) == "" {
		bad = append(bad, web.Field{Field: "title", Message: "is missing"})
	}
	if strings.TrimSpace(in.Text) == "" {
		bad = append(bad, web.Field{Field: "text", Message: "is missing"})
	}
	for _, g := range gap.FindAllString(in.Text, -1) {
		if !slices.Contains(knownGaps, g) {
			bad = append(bad, web.Field{Field: "text", Message: "has a gap that nobody can fill: " + g})
		}
	}
	return bad
}
