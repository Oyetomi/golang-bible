package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A Workspace is the folder the reader edits. The originals under exercises/
// are never touched, so a clean copy always exists.
type Workspace struct{ Root string }

// module is the folder that holds go.mod, where `go test` runs.
func (w Workspace) module(e *Exercise) string { return filepath.Join(w.Root, e.Track.ID) }

// dir is the folder that holds this exercise's files.
func (w Workspace) dir(e *Exercise) string {
	if e.Track.Kind == kindProject {
		return w.module(e)
	}
	return filepath.Join(w.module(e), e.Slug)
}

func (w Workspace) meta(parts ...string) string {
	return filepath.Join(append([]string{w.Root, ".bible"}, parts...)...)
}

func (w Workspace) snapshot(e *Exercise) string { return w.meta("start", e.Track.ID, e.Slug) }

// prepare adds the exercise's starter files and tests. It adds starter files
// only once, so a file the reader renamed or deleted does not come back.
//
// It replaces a file of the reader's only when a project step says so. Then it
// saves their files first and returns the folder with the copy.
func (w Workspace) prepare(e *Exercise) (saved string, err error) {
	if exists(w.snapshot(e)) && exists(w.dir(e)) {
		_, err := w.syncTests(e)
		return "", err
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		err := copyFile(filepath.Join(w.module(e), name), filepath.Join(e.Track.Dir, name), false)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	if saved, err = w.replace(e); err != nil {
		return saved, err
	}
	if err := copyTree(w.dir(e), e.starter(), false); err != nil {
		return saved, err
	}
	// This step's tests may replace older ones. That isn't an edit by the reader.
	if err := copyTree(w.dir(e), e.tests(), true); err != nil {
		return saved, err
	}
	if _, err := w.syncTests(e); err != nil {
		return saved, err
	}
	return saved, copyTree(w.snapshot(e), w.dir(e), true)
}

// replace takes away the files that a step no longer needs and puts its given
// files in place. When that would cost the reader any code, it saves all of
// their files first and returns the folder.
func (w Workspace) replace(e *Exercise) (saved string, err error) {
	given, err := listFiles(e.given())
	if err != nil {
		return "", err
	}
	theirs := false
	for _, name := range given {
		same, err := sameFile(filepath.Join(w.dir(e), name), filepath.Join(e.given(), name))
		if err != nil {
			return "", err
		}
		theirs = theirs || !same && isTheirs(name)
	}
	for _, name := range e.Remove {
		theirs = theirs || exists(filepath.Join(w.dir(e), name)) && isTheirs(name)
	}
	if theirs {
		if saved, err = w.backup(e); err != nil {
			return "", err
		}
	}
	for _, name := range e.Remove {
		if !filepath.IsLocal(name) {
			return saved, fmt.Errorf("%s: remove names %s, which is outside the project", e.ID(), name)
		}
		if err := os.Remove(filepath.Join(w.dir(e), name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return saved, err
		}
	}
	return saved, copyTree(w.dir(e), e.given(), true)
}

// isTheirs tells the reader's code from the files that the runner looks after.
func isTheirs(name string) bool {
	ext := filepath.Ext(name) // go.mod and go.sum, and the same pair for tools
	return !strings.HasSuffix(name, "_test.go") && ext != ".mod" && ext != ".sum"
}

// sameFile reports whether the reader's file is missing or equal to want.
func sameFile(theirs, want string) (bool, error) {
	a, err := os.ReadFile(theirs)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(want)
	return bytes.Equal(a, b), err
}

// syncTests puts the original acceptance tests back, so a changed test can't
// turn a broken program green. It returns the files that had been changed;
// those are backed up first.
func (w Workspace) syncTests(e *Exercise) (changed []string, err error) {
	tests, err := e.acceptance()
	if err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(tests)) {
		want, err := os.ReadFile(tests[name])
		if err != nil {
			return changed, err
		}
		path := filepath.Join(w.dir(e), name)
		got, err := os.ReadFile(path)
		switch {
		case err == nil && bytes.Equal(got, want):
			continue
		case err == nil:
			if len(changed) == 0 {
				if _, err := w.backup(e); err != nil {
					return changed, err
				}
			}
			changed = append(changed, name)
		case !errors.Is(err, fs.ErrNotExist):
			return changed, err
		}
		if err := writeFile(path, want); err != nil {
			return changed, err
		}
	}
	return changed, nil
}

// backup copies the reader's current files aside and returns the new folder.
func (w Workspace) backup(e *Exercise) (string, error) {
	base := w.meta("backups", e.Track.ID+"-"+e.Slug+"-"+time.Now().Format("20060102-150405"))
	to := base
	for n := 2; exists(to); n++ { // two backups can fall in the same second
		to = fmt.Sprintf("%s-%d", base, n)
	}
	return to, copyTree(to, w.dir(e), true)
}

// reset backs up the reader's files and returns the exercise to how it began.
func (w Workspace) reset(e *Exercise) (string, error) {
	saved, err := w.backup(e)
	if err != nil {
		return "", err
	}
	if err := os.RemoveAll(w.dir(e)); err != nil {
		return saved, err
	}
	return saved, copyTree(w.dir(e), w.snapshot(e), true)
}

// solve backs up the reader's files and puts the reference files over them.
func (w Workspace) solve(e *Exercise) (string, error) {
	saved, err := w.backup(e)
	if err != nil {
		return "", err
	}
	return saved, copyTree(w.dir(e), e.reference(), true)
}

// catchUp fills in the reference for every earlier step of a project.
func (w Workspace) catchUp(e *Exercise) (string, error) {
	saved := ""
	if exists(w.dir(e)) {
		var err error
		if saved, err = w.backup(e); err != nil {
			return "", err
		}
	}
	for _, step := range e.upTo() {
		if step == e {
			break
		}
		if _, err := w.prepare(step); err != nil {
			return saved, err
		}
		if err := copyTree(w.dir(step), step.reference(), true); err != nil {
			return saved, err
		}
	}
	return saved, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func copyTree(dst, src string, overwrite bool) error {
	names, err := listFiles(src)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := copyFile(filepath.Join(dst, name), filepath.Join(src, name), overwrite); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(dst, src string, overwrite bool) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if !overwrite && exists(dst) {
		return nil
	}
	return writeFile(dst, data)
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// State is the reader's progress, saved in the workspace.
type State struct {
	Current string               `json:"current,omitempty"`
	Done    map[string]time.Time `json:"done"`
	Hints   map[string]int       `json:"hints"`
	// Filled marks exercises whose files came from the reference. Later project
	// steps can build on them, but they don't count as finished.
	Filled map[string]bool `json:"filled"`
}

func (s *State) done(e *Exercise) bool { return !s.Done[e.ID()].IsZero() }

// settled reports whether later steps can build on this one.
func (s *State) settled(e *Exercise) bool { return s.done(e) || s.Filled[e.ID()] }

func (w Workspace) load() (*State, error) {
	s := &State{Done: map[string]time.Time{}, Hints: map[string]int{}, Filled: map[string]bool{}}
	data, err := os.ReadFile(w.meta("state.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("%s is damaged (%w); fix it or delete it to start counting again", w.meta("state.json"), err)
	}
	return s, nil
}

// save replaces the file in one step, so a crash can't leave half of it.
func (w Workspace) save(s *State) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := w.meta("state.json.tmp")
	if err := writeFile(tmp, append(data, '\n')); err != nil {
		return err
	}
	return os.Rename(tmp, w.meta("state.json"))
}
