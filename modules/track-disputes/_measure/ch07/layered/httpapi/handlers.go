package httpapi

import (
	"errors"
	"log"
	"net/http"

	"measure/layered/app"
	"measure/layered/domain"
	"measure/web"
)

type api struct{ service *app.Service }

// New returns the handlers for service.
func New(service *app.Service) http.Handler {
	a := api{service: service}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /templates", a.create)
	mux.HandleFunc("GET /templates", a.all)
	mux.HandleFunc("GET /templates/{id}", a.get)
	mux.HandleFunc("PUT /templates/{id}", a.change)
	mux.HandleFunc("DELETE /templates/{id}", a.remove)
	return mux
}

func (a api) create(w http.ResponseWriter, r *http.Request) {
	var in Template
	if !web.Read(w, r, &in) {
		return
	}
	t, err := a.service.Create(r.Context(), toDetails(in))
	if err != nil {
		refuse(w, err)
		return
	}
	web.Write(w, http.StatusCreated, fromTemplate(t))
}

func (a api) all(w http.ResponseWriter, r *http.Request) {
	list, err := a.service.List(r.Context())
	if err != nil {
		refuse(w, err)
		return
	}
	out := make([]Template, len(list))
	for i, t := range list {
		out[i] = fromTemplate(t)
	}
	web.Write(w, http.StatusOK, out)
}

func (a api) get(w http.ResponseWriter, r *http.Request) {
	t, err := a.service.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		refuse(w, err)
		return
	}
	web.Write(w, http.StatusOK, fromTemplate(t))
}

func (a api) change(w http.ResponseWriter, r *http.Request) {
	var in Template
	if !web.Read(w, r, &in) {
		return
	}
	t, err := a.service.Change(r.Context(), r.PathValue("id"), toDetails(in))
	if err != nil {
		refuse(w, err)
		return
	}
	web.Write(w, http.StatusOK, fromTemplate(t))
}

func (a api) remove(w http.ResponseWriter, r *http.Request) {
	if err := a.service.Remove(r.Context(), r.PathValue("id")); err != nil {
		refuse(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// refuse turns an error into an answer.
func refuse(w http.ResponseWriter, err error) {
	if invalid, ok := errors.AsType[*domain.InvalidError](err); ok {
		web.Refuse(w, http.StatusUnprocessableEntity, "validation_failed", err.Error(), fromProblems(invalid.Problems)...)
		return
	}
	if errors.Is(err, domain.ErrNotFound) {
		web.Refuse(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	log.Printf("templates: %v", err)
	web.Refuse(w, http.StatusInternalServerError, "internal", "something went wrong on our side")
}
