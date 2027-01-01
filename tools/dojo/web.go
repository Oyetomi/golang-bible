package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// The desk is the page /dojo of the book: the task on the left, an editor and
// the checks on the right. The page can't run Go, so dojo does it. It stands in
// front of the book on one address, answers /dojo/api/ itself, and hands every
// other request to the book.
//
// A page that runs programs on this computer has to be closed to everybody
// else. It listens on 127.0.0.1 only, it answers only to its own name (so a
// website can't point a name of its own at it), and it refuses changes that
// come from another website.

// deskTracks are the tracks that the page offers.
var deskTracks = []string{"basics", "collections", "types", "functions", "together"}

// deskLimit is how long a program may run. The page also checks code that is
// half written, such as a loop whose end is still missing.
const deskLimit = 5 * time.Second

type desk struct {
	app  *App
	book *httputil.ReverseProxy
	mu   sync.Mutex // one change to the workspace at a time
	runs sync.Mutex // one check at a time; saving doesn't wait for it
}

func (a *App) newDesk(book string) (*desk, error) {
	target, err := url.Parse(book)
	if err != nil {
		return nil, err
	}
	quiet, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}
	app := *a
	app.out, app.interactive, app.p, app.limit = quiet, false, palette{}, deskLimit
	return &desk{app: &app, book: &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(target); r.Out.Host = r.In.Host },
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "The book is still starting. Load this page again in a moment.", http.StatusBadGateway)
		},
	}}, nil
}

func (d *desk) handler(addr string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /dojo/api/list", d.answer(d.list))
	mux.Handle("GET /dojo/api/files", d.answer(d.files))
	mux.Handle("POST /dojo/api/start", d.answer(d.start))
	mux.Handle("POST /dojo/api/save", d.answer(d.save))
	mux.Handle("POST /dojo/api/run", d.answer(d.prepareRun))
	mux.Handle("POST /dojo/api/hint", d.answer(d.hint))
	mux.Handle("POST /dojo/api/reset", d.answer(d.reset))
	mux.Handle("POST /dojo/api/editor", d.answer(d.editor))
	mux.Handle("/", d.book)

	_, port, _ := net.SplitHostPort(addr)
	names := []string{"localhost:" + port, "127.0.0.1:" + port}
	safe := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(names, r.Host) {
			http.Error(w, "dojo only answers to localhost", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		// The chapters then know that dojo can tell them what is solved.
		if _, err := r.Cookie("dojo"); err != nil {
			http.SetCookie(w, &http.Cookie{Name: "dojo", Value: "1", Path: "/", SameSite: http.SameSiteStrictMode})
		}
		safe.ServeHTTP(w, r)
	})
}

func (d *desk) serve(ctx context.Context, addr string) error {
	srv := &http.Server{Addr: addr, Handler: d.handler(addr), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func hiddenPort() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	_, port, err := net.SplitHostPort(l.Addr().String())
	return port, err
}

// findDesk finds this book when dojo has started it already. Another copy of
// the book, or one that runs without dojo, doesn't count.
func findDesk(ports []string, root string) string {
	client := http.Client{Timeout: 700 * time.Millisecond}
	for _, port := range ports {
		res, err := client.Get("http://localhost:" + port + "/dojo/api/list")
		if err != nil {
			continue
		}
		var list struct{ Book string }
		err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&list)
		res.Body.Close()
		if err == nil && list.Book == root {
			return "http://localhost:" + port
		}
	}
	return ""
}

// ask is what the page sends. ID names the exercise.
type ask struct {
	ID    string     `json:"id"`
	Files []deskFile `json:"files"`
}

type deskFile struct {
	Name    string `json:"name"`
	Text    string `json:"text"`
	Version string `json:"version"` // changes with the text, and tells an old copy from a new one
}

type problem struct {
	status int
	text   string
	files  []deskFile
}

func (p problem) Error() string { return p.text }

func (d *desk) answer(do func(context.Context, *Exercise, ask) (any, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := ask{ID: r.URL.Query().Get("id")}
		if r.Method == http.MethodPost {
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
				reply(w, http.StatusBadRequest, map[string]any{"error": "The page sent something that dojo can't read."})
				return
			}
		}
		out, err := func() (any, error) {
			d.mu.Lock()
			defer d.mu.Unlock()
			st, err := d.app.work.loadState() // a dojo in the terminal may have changed it
			if err != nil {
				return nil, err
			}
			d.app.state = st
			var e *Exercise
			if q.ID != "" {
				if e = d.find(q.ID); e == nil {
					return nil, problem{status: http.StatusNotFound, text: "This page has no exercise with that name."}
				}
			} else if r.Method == http.MethodPost || strings.HasSuffix(r.URL.Path, "/files") {
				return nil, problem{status: http.StatusBadRequest, text: "Which exercise?"}
			}
			return do(r.Context(), e, q)
		}()
		if check, ok := out.(func() (any, error)); ok && err == nil {
			out, err = check()
		}
		var p problem
		switch {
		case errors.As(err, &p):
			reply(w, p.status, map[string]any{"error": p.text, "files": p.files})
		case err != nil:
			reply(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		default:
			reply(w, http.StatusOK, out)
		}
	})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (d *desk) find(id string) *Exercise {
	for _, track := range deskTracks {
		if t := d.app.catalog.track(track); t != nil {
			for _, e := range t.Exercises {
				if e.ID() == id {
					return e
				}
			}
		}
	}
	return nil
}

func (d *desk) list(context.Context, *Exercise, ask) (any, error) {
	type item struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Done  bool   `json:"done"`
	}
	type track struct {
		Title     string `json:"title"`
		Exercises []item `json:"exercises"`
	}
	var tracks []track
	open := ""
	for _, id := range deskTracks {
		t := d.app.catalog.track(id)
		if t == nil {
			continue
		}
		out := track{Title: t.Title}
		for _, e := range t.Exercises {
			done := d.app.state.done(e)
			out.Exercises = append(out.Exercises, item{e.ID(), e.Title, done})
			if !done && open == "" {
				open = e.ID()
			}
		}
		tracks = append(tracks, out)
	}
	if cur := d.find(d.app.state.Current); cur != nil && !d.app.state.done(cur) {
		open = cur.ID()
	}
	return map[string]any{
		"book": d.app.catalog.BibleRoot, "tracks": tracks, "open": cmp.Or(open, tracks[0].Exercises[0].ID),
		"go": strings.TrimPrefix(runtime.Version(), "go"), "folder": shortHome(d.app.work.Root), "editor": editorName(),
	}, nil
}

func (d *desk) readFiles(e *Exercise) ([]deskFile, error) {
	var files []deskFile
	for _, name := range e.Edit {
		text, err := os.ReadFile(filepath.Join(d.app.work.dir(e), filepath.FromSlash(name)))
		if err != nil {
			return nil, err
		}
		files = append(files, deskFile{name, string(text), textVersion(text)})
	}
	return files, nil
}

func textVersion(text []byte) string { return fmt.Sprintf("%x", sha256.Sum256(text))[:16] }

func (d *desk) files(_ context.Context, e *Exercise, _ ask) (any, error) {
	files, err := d.readFiles(e)
	return map[string]any{"files": files}, err
}

// page is all that the browser needs for one exercise.
func (d *desk) page(e *Exercise) (any, error) {
	files, err := d.readFiles(e)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": e.ID(), "title": e.Title, "task": e.Task, "example": e.Example, "lesson": e.Lesson, "explain": e.Explain,
		"hints": e.Hints[:min(d.app.state.Hints[e.ID()], len(e.Hints))], "hintCount": len(e.Hints),
		"done": d.app.state.done(e), "files": files, "editor": editorName(),
	}, nil
}

// editorName is what the page calls the reader's editor, or "" when dojo
// doesn't know one that opens folders.
func editorName() string {
	if usesZed() {
		return "Zed"
	}
	if cmd, folders := editorCommand(); folders {
		name := filepath.Base(cmd[0])
		return strings.ToUpper(name[:1]) + name[1:]
	}
	return ""
}

func shortHome(path string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
			return "~/" + filepath.ToSlash(rest)
		}
	}
	return path
}

func (d *desk) start(_ context.Context, e *Exercise, _ ask) (any, error) {
	if err := d.app.openExercise(e, false); err != nil {
		return nil, err
	}
	return d.page(e)
}

// save writes the reader's text, unless the file has changed since the page read
// it. Then the page gets the newer text and asks which one to keep.
func (d *desk) save(_ context.Context, e *Exercise, q ask) (any, error) {
	now, err := d.readFiles(e)
	if err != nil {
		return nil, err
	}
	for _, f := range q.Files {
		i := slices.IndexFunc(now, func(have deskFile) bool { return have.Name == f.Name })
		if i < 0 {
			return nil, problem{status: http.StatusBadRequest, text: f.Name + " isn't a file of this exercise."}
		}
		if now[i].Version != f.Version && now[i].Text != f.Text {
			return nil, problem{http.StatusConflict, "This file was changed in another editor.", now}
		}
	}
	for _, f := range q.Files {
		if err := writeFile(filepath.Join(d.app.work.dir(e), filepath.FromSlash(f.Name)), []byte(f.Text)); err != nil {
			return nil, err
		}
	}
	return d.files(nil, e, q)
}

type deskRule struct {
	Name    string   `json:"name"`
	OK      bool     `json:"ok"`
	Details []string `json:"details"`
	More    int      `json:"more"`
}

// prepareRun answers with the check itself, which runs when the workspace is
// free again. A slow program then doesn't keep the page from saving.
func (d *desk) prepareRun(ctx context.Context, e *Exercise, _ ask) (any, error) {
	if _, err := d.app.work.syncTests(e); err != nil {
		return nil, err
	}
	return func() (any, error) { return d.run(ctx, e) }, nil
}

func (d *desk) run(ctx context.Context, e *Exercise) (any, error) {
	d.runs.Lock()
	defer d.runs.Unlock()
	rules := []deskRule{}
	res, err := d.app.runRules(ctx, e, false, func(r Rule) {
		first, more := firstCase(r.Details)
		rules = append(rules, deskRule{r.Name, r.OK, first, more})
	})
	if err != nil {
		return nil, err
	}
	passed := len(res.Build) == 0 && res.passed()
	if passed {
		if err := d.solved(e); err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"stuck":  res.TimedOut,
		"passed": passed, "build": res.Build, "rules": rules, "panicked": res.Panicked, "log": res.ExtraLog, "ms": res.Took.Milliseconds(),
	}, nil
}

// solved marks the exercise as done, unless dojo itself filled it in.
func (d *desk) solved(e *Exercise) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	st, err := d.app.work.loadState()
	if err != nil {
		return err
	}
	d.app.state = st
	if st.Filled[e.ID()] {
		return nil
	}
	return d.app.markDone(e)
}

func (d *desk) hint(_ context.Context, e *Exercise, _ ask) (any, error) {
	if err := d.app.showHint(e); err != nil {
		return nil, err
	}
	return map[string]any{"hints": e.Hints[:min(d.app.state.Hints[e.ID()], len(e.Hints))]}, nil
}

func (d *desk) reset(_ context.Context, e *Exercise, _ ask) (any, error) {
	if err := d.app.resetExercise(e); err != nil {
		return nil, err
	}
	return d.files(nil, e, ask{})
}

func (d *desk) editor(_ context.Context, e *Exercise, _ ask) (any, error) {
	d.app.openInEditor(e)
	return map[string]any{}, nil
}
