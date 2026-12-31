package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFindSiteOnlyBelievesThisBook(t *testing.T) {
	serve := func(body string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
		t.Cleanup(srv.Close)
		return srv.URL[strings.LastIndex(srv.URL, ":")+1:]
	}
	other, book := serve(`{"name":"Somebody else's project"}`), serve(`{"name":"The Go Bible"}`)
	if got := findSite([]string{other, book}); got != "http://localhost:"+book {
		t.Errorf("findSite = %q, want the port of the book, %s", got, book)
	}
	if got := findSite([]string{other}); got != "" {
		t.Errorf("findSite = %q for another project, want nothing", got)
	}
	if got := freePort([]string{other, "1"}); got != "1" {
		t.Errorf("freePort = %q, want the port that nobody uses", got)
	}
}

func TestSavedAtNoticesASave(t *testing.T) {
	app, ex, _ := testApp(t, "basics/01-welcome")
	if err := app.openExercise(ex, false); err != nil {
		t.Fatal(err)
	}
	before := app.savedAt(ex)
	if before == "" || before != app.savedAt(ex) {
		t.Fatal("savedAt has to stay the same while nobody saves")
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(app.work.dir(ex), "welcome.go"), later, later); err != nil {
		t.Fatal(err)
	}
	if app.savedAt(ex) == before {
		t.Error("a save went unnoticed")
	}
}
