package web_test

import (
	"go/build"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"shiftboard/board"
	"shiftboard/web"
)

const chi = "github.com/go-chi/chi/v5"

func TestServer(t *testing.T) {
	noon := func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }
	server := func(perMinute int) http.Handler {
		b := board.New()
		b.Add("Saturday", "barista")
		return web.Server(b, perMinute, noon)
	}
	t.Run("go.mod requires chi", func(t *testing.T) {
		text, err := os.ReadFile("../go.mod")
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`(?m)^\s*(require\s+)?` + regexp.QuoteMeta(chi) + `\s+v5`).Match(text) {
			t.Errorf("go.mod has no line for %s; run `go get %s@v5.5.0` in the folder that holds go.mod", chi, chi)
		}
	})
	t.Run("package web imports chi", func(t *testing.T) {
		pkg, err := build.ImportDir(".", 0)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(pkg.Imports, chi) {
			t.Errorf("no file in web imports %q, so the module isn't used yet", chi)
		}
	})
	t.Run("the health check answers 200", func(t *testing.T) {
		if res := call(server(5), "GET", "/healthz", ""); res.Code != 200 {
			t.Errorf("GET /healthz answered %s; want 200", answer(res))
		}
	})
	t.Run("the shift board still works", func(t *testing.T) {
		h := server(5)
		for _, sent := range []struct {
			method, path, body string
			want               int
		}{
			{"GET", "/shifts", "", 200},
			{"POST", "/shifts", newShift, 201},
			{"POST", "/shifts/2/take", `{"name": "Ada"}`, 200},
		} {
			if res := call(h, sent.method, sent.path, sent.body); res.Code != sent.want {
				t.Errorf("%s %s answered %s; want %d", sent.method, sent.path, answer(res), sent.want)
			}
		}
	})
	t.Run("the shift board is limited and the health check is not", func(t *testing.T) {
		h := server(5)
		for i := range 5 {
			if res := call(h, "GET", "/shifts", ""); res.Code != 200 {
				t.Fatalf("the limit is 5 a minute, and request %d to /shifts was answered %d, want 200", i+1, res.Code)
			}
		}
		if res := call(h, "GET", "/shifts", ""); res.Code != 429 {
			t.Errorf("the limit is 5 a minute, and request 6 to /shifts was answered %d, want 429", res.Code)
		}
		for i := range 20 {
			if res := call(h, "GET", "/healthz", ""); res.Code != 200 {
				t.Fatalf("the client has no tokens left, and its request %d to /healthz was answered %d, want 200: a monitor must always get through", i+1, res.Code)
			}
		}
	})
	t.Run("health checks don't use up tokens", func(t *testing.T) {
		h := server(5)
		for range 20 {
			call(h, "GET", "/healthz", "")
		}
		if res := call(h, "GET", "/shifts", ""); res.Code != 200 {
			t.Errorf("after 20 health checks the first request to /shifts was answered %d, want 200", res.Code)
		}
	})
	t.Run("all shift addresses share one bucket", func(t *testing.T) {
		h := server(5)
		for range 5 {
			call(h, "GET", "/shifts", "")
		}
		for _, path := range []string{"/shifts", "/shifts/1/take"} {
			if res := call(h, "POST", path, `{"name": "Ada"}`); res.Code != 429 {
				t.Errorf("GET /shifts used all 5 tokens, and then POST %s was answered %d, want 429; is Limit called more than once? Every call makes new buckets", path, res.Code)
			}
		}
	})
	t.Run("main.go serves web.Server", func(t *testing.T) {
		text, err := os.ReadFile("../main.go")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(text), "web.Server(") {
			t.Error("main.go doesn't call web.Server, so the program you start has no limit and no /healthz")
		}
	})
}
