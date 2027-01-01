package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type deskClient struct {
	t *testing.T
	h http.Handler
}

func testDesk(t *testing.T) (deskClient, *App) {
	t.Helper()
	book := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("the book: " + r.URL.Path)) }))
	t.Cleanup(book.Close)
	app, _, _ := testApp(t, "basics/01-welcome")
	d, err := app.newDesk(book.URL)
	if err != nil {
		t.Fatal(err)
	}
	return deskClient{t, d.handler("127.0.0.1:3001")}, app
}

func (c deskClient) do(method, path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = "localhost:3001"
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	return w
}

func (c deskClient) ask(path, body string, status int, into any) {
	c.t.Helper()
	w := c.do("POST", "/dojo/api/"+path, body, nil)
	if w.Code != status {
		c.t.Fatalf("%s %s: status %d, want %d: %s", path, body, w.Code, status, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
		c.t.Fatal(err)
	}
}

func TestDeskIsClosedToOtherWebsites(t *testing.T) {
	c, _ := testDesk(t)
	const start = `{"id":"basics/01-welcome"}`
	for name, tc := range map[string]struct {
		change func(*http.Request)
		want   int
	}{
		"the page itself":                    {func(r *http.Request) { r.Header.Set("Origin", "http://localhost:3001") }, 200},
		"another website":                    {func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, 403},
		"another website, by fetch metadata": {func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403},
		"another program on this computer":   {func(r *http.Request) { r.Header.Set("Origin", "http://localhost:3000") }, 403},
		"a name that points here":            {func(r *http.Request) { r.Host = "evil.example:3001" }, 403},
	} {
		if got := c.do("POST", "/dojo/api/start", start, tc.change).Code; got != tc.want {
			t.Errorf("%s: status %d, want %d", name, got, tc.want)
		}
	}
	if w := c.do("GET", "/part-1/go-fundamentals", "", nil); w.Body.String() != "the book: /part-1/go-fundamentals" {
		t.Errorf("a page of the book: %d %q", w.Code, w.Body)
	}
	if w := c.do("GET", "/", "", func(r *http.Request) { r.Host = "evil.example" }); w.Code != http.StatusForbidden {
		t.Errorf("the book under another name: status %d", w.Code)
	}
}

func TestDeskSolvesAnExercise(t *testing.T) {
	c, app := testDesk(t)
	const id = "basics/01-welcome"
	var page struct{ Files []deskFile }
	c.ask("start", `{"id":"`+id+`"}`, 200, &page)
	onDisk := filepath.Join(app.work.Root, "basics", "01-welcome", "welcome.go")
	send := func(f deskFile) string { b, _ := json.Marshal(ask{ID: id, Files: []deskFile{f}}); return string(b) }

	var result struct {
		Passed bool
		Build  []string
		Rules  []deskRule
	}
	c.ask("run", `{"id":"`+id+`"}`, 200, &result)
	if result.Passed || len(result.Rules) == 0 || result.Rules[0].OK || len(result.Rules[0].Details) == 0 {
		t.Fatalf("the starter gave %+v, want rules that fail and say why", result)
	}

	file := page.Files[0]
	broken := file
	broken.Text = "package basics\n\nfunc Welcome( {\n"
	var after struct{ Files []deskFile }
	c.ask("save", send(broken), 200, &after)
	c.ask("run", `{"id":"`+id+`"}`, 200, &result)
	if result.Passed || len(result.Build) == 0 {
		t.Fatalf("code that doesn't compile gave %+v", result)
	}

	// Somebody saves in another editor. The older copy must not win.
	answer, err := os.ReadFile(filepath.Join(app.catalog.track("basics").Exercises[0].referenceDir(), "welcome.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(onDisk, answer, 0o644); err != nil {
		t.Fatal(err)
	}
	stale := after.Files[0]
	stale.Text += "// typed in the browser\n"
	var conflict struct{ Files []deskFile }
	c.ask("save", send(stale), http.StatusConflict, &conflict)
	if got, _ := os.ReadFile(onDisk); string(got) != string(answer) {
		t.Fatal("an old copy in the browser replaced a newer file")
	}
	if len(conflict.Files) != 1 || conflict.Files[0].Text != string(answer) {
		t.Errorf("the page wasn't told about the newer text: %+v", conflict)
	}

	c.ask("run", `{"id":"`+id+`"}`, 200, &result)
	if !result.Passed {
		t.Fatalf("the right answer gave %+v", result)
	}
	st, err := app.work.loadState()
	if err != nil || st.Done[id].IsZero() {
		t.Errorf("the exercise isn't marked as done: %v", err)
	}

	// A dojo in the terminal that started earlier knows nothing of this.
	app.state.Hints[id] = 1
	if err := app.work.saveState(app.state); err != nil {
		t.Fatal(err)
	}
	if st, _ := app.work.loadState(); st.Done[id].IsZero() || st.Hints[id] != 1 {
		t.Error("the terminal's older progress replaced the page's")
	}
}

func TestDeskWritesOnlyTheFilesOfTheExercise(t *testing.T) {
	c, app := testDesk(t)
	var out map[string]any
	c.ask("start", `{"id":"basics/01-welcome"}`, 200, &out)
	for _, name := range []string{"../../../outside.go", "welcome_test.go", "/tmp/outside.go", "new.go"} {
		body, _ := json.Marshal(ask{ID: "basics/01-welcome", Files: []deskFile{{Name: name, Text: "package x"}}})
		c.ask("save", string(body), http.StatusBadRequest, &out)
	}
	if exists(filepath.Join(app.work.Root, "..", "outside.go")) || exists(filepath.Join(app.work.Root, "basics", "01-welcome", "new.go")) {
		t.Error("a file was written outside the exercise")
	}
	c.ask("start", `{"id":"disputes/01-1"}`, http.StatusNotFound, &out)
	c.ask("start", `{"id":"../../etc"}`, http.StatusNotFound, &out)
}

// The page runs code while somebody is still writing it.
func TestDeskStopsALoopThatNeverEnds(t *testing.T) {
	c, _ := testDesk(t)
	const id = "basics/01-welcome"
	var page struct{ Files []deskFile }
	c.ask("start", `{"id":"`+id+`"}`, 200, &page)
	loop := page.Files[0]
	loop.Text = "package welcome\n\nfunc Welcome(name string) string {\n\tfor {\n\t}\n}\n"
	send := func(f deskFile) string { b, _ := json.Marshal(ask{ID: id, Files: []deskFile{f}}); return string(b) }
	var after struct{ Files []deskFile }
	c.ask("save", send(loop), 200, &after)

	done := make(chan struct{ Passed, Stuck bool })
	go func() {
		var res struct{ Passed, Stuck bool }
		_ = json.Unmarshal(c.do("POST", "/dojo/api/run", `{"id":"`+id+`"}`, nil).Body.Bytes(), &res)
		done <- res
	}()
	time.Sleep(time.Second) // the program is running or being built
	started := time.Now()
	c.ask("save", send(after.Files[0]), 200, &after)
	if took := time.Since(started); took > 2*time.Second {
		t.Errorf("saving waited %v for the running program", took)
	}
	select {
	case res := <-done:
		if res.Passed || !res.Stuck {
			t.Errorf("an endless loop gave %+v", res)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("the endless loop was never stopped")
	}
}

func TestFindDeskSkipsAnotherCopyOfTheBook(t *testing.T) {
	c, app := testDesk(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(c.do("GET", r.URL.Path, "", nil).Body.Bytes())
	}))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":")+1:]
	if got := findDesk([]string{port}, app.catalog.BibleRoot); !strings.HasSuffix(got, ":"+port) {
		t.Errorf("this book was not found: %q", got)
	}
	if got := findDesk([]string{port}, "/another/copy"); got != "" {
		t.Errorf("another copy was taken for this book: %q", got)
	}
}

func TestTheInnerAddressIsNotShown(t *testing.T) {
	var out strings.Builder
	f := &lineFilter{to: &out, drop: ":50400"}
	for _, part := range []string{"Next.js\n - Local: http://127.0", ".0.1:50400\n", "Ready\nhalf"} {
		if n, err := f.Write([]byte(part)); n != len(part) || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	if out.String() != "Next.js\nReady\n" {
		t.Errorf("shown: %q", out.String())
	}
}

func TestTheAppStartsThisBook(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the app is for macOS")
	}
	_, app := testDesk(t)
	dir := t.TempDir()
	for range 2 { // the second time brings it up to date
		if _, err := writeApp(dir, app.catalog.BibleRoot); err != nil {
			t.Fatal(err)
		}
	}
	start, err := os.ReadFile(filepath.Join(dir, appName+".app", "Contents", "Resources", "Start.command"))
	if err != nil || !strings.Contains(string(start), "cd '"+app.catalog.BibleRoot+"' && go run -C tools/dojo . book") {
		t.Errorf("Start.command: %v\n%s", err, start)
	}
	if out, err := exec.Command("plutil", "-lint", filepath.Join(dir, appName+".app", "Contents", "Info.plist")).CombinedOutput(); err != nil {
		t.Errorf("Info.plist: %s", out)
	}
	other := filepath.Join(dir, "other")
	if err := os.MkdirAll(filepath.Join(other, appName+".app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := writeApp(other, app.catalog.BibleRoot); err == nil {
		t.Error("an app that isn't from dojo was changed")
	}
}
