package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	kindExercises = "exercises" // separate small packages
	kindProject   = "project"   // one program that grows step by step
)

// A Track is one folder under exercises/.
type Track struct {
	ID    string `json:"-"`
	Dir   string `json:"-"`
	Title string `json:"title"`
	Order int    `json:"order"`
	Kind  string `json:"kind"`
	About string `json:"about"`

	Exercises []*Exercise `json:"-"`
}

// An Exercise is one folder inside a track:
//
//	exercise.json   what to do, hints and the closing question
//	starter/        files the reader begins with
//	given/          files that replace the reader's own; only in a project
//	tests/          acceptance tests; the runner keeps them unmodified
//	reference/      one correct version of the files that change
type Exercise struct {
	Track *Track `json:"-"`
	Slug  string `json:"-"`
	Dir   string `json:"-"`
	Index int    `json:"-"`

	Title   string   `json:"title"`
	Lesson  string   `json:"lesson"`
	Task    string   `json:"task"`
	Example string   `json:"example,omitempty"`
	Edit    []string `json:"edit"`
	Race    bool     `json:"race,omitempty"`
	// Remove lists files of earlier steps that this step takes away, such as
	// tests of a rule that has changed.
	Remove  []string `json:"remove,omitempty"`
	Hints   []string `json:"hints"`
	Explain string   `json:"explain"`
}

// ID names an exercise in commands and in saved progress.
func (e *Exercise) ID() string { return e.Track.ID + "/" + e.Slug }

func (e *Exercise) starter() string   { return filepath.Join(e.Dir, "starter") }
func (e *Exercise) given() string     { return filepath.Join(e.Dir, "given") }
func (e *Exercise) tests() string     { return filepath.Join(e.Dir, "tests") }
func (e *Exercise) reference() string { return filepath.Join(e.Dir, "reference") }

// upTo returns the exercises whose files belong in this exercise's folder: the
// earlier steps of a project as well as this one, or this exercise alone.
func (e *Exercise) upTo() []*Exercise {
	if e.Track.Kind == kindProject {
		return e.Track.Exercises[:e.Index+1]
	}
	return []*Exercise{e}
}

// acceptance maps the name of every test that holds at this step to its
// original. A later step can replace or remove a test of an earlier one.
func (e *Exercise) acceptance() (map[string]string, error) {
	files := map[string]string{}
	for _, step := range e.upTo() {
		for _, name := range step.Remove {
			delete(files, filepath.FromSlash(name))
		}
		names, err := listFiles(step.tests())
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			files[name] = filepath.Join(step.tests(), name)
		}
	}
	return files, nil
}

type Catalog struct{ Tracks []*Track }

func (c *Catalog) all() []*Exercise {
	var all []*Exercise
	for _, t := range c.Tracks {
		all = append(all, t.Exercises...)
	}
	return all
}

func loadCatalog(dir string) (*Catalog, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*", "track.json"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no tracks found in %s", dir)
	}
	c := &Catalog{}
	for _, path := range paths {
		t, err := loadTrack(filepath.Dir(path))
		if err != nil {
			return nil, err
		}
		c.Tracks = append(c.Tracks, t)
	}
	slices.SortFunc(c.Tracks, func(a, b *Track) int { return cmp.Compare(a.Order, b.Order) })
	return c, nil
}

func loadTrack(dir string) (*Track, error) {
	t := &Track{ID: filepath.Base(dir), Dir: dir}
	if err := readJSON(filepath.Join(dir, "track.json"), t); err != nil {
		return nil, err
	}
	if t.Kind != kindExercises && t.Kind != kindProject {
		return nil, fmt.Errorf("%s: kind must be %q or %q", dir, kindExercises, kindProject)
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*", "exercise.json"))
	if err != nil {
		return nil, err
	}
	slices.Sort(paths) // folder names start with a number
	for i, path := range paths {
		e := &Exercise{Track: t, Dir: filepath.Dir(path), Slug: filepath.Base(filepath.Dir(path)), Index: i}
		if err := readJSON(path, e); err != nil {
			return nil, err
		}
		t.Exercises = append(t.Exercises, e)
	}
	if len(t.Exercises) == 0 {
		return nil, fmt.Errorf("%s has no exercises", dir)
	}
	return t, nil
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields() // a misspelled field should not vanish silently
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// A folder is called 03-over-http, or 02-1-the-contract for step 1 of chapter 2.
var numberPrefix = regexp.MustCompile(`^\d+-(\d+-)?`)

// find resolves what a reader typed: "checkout", "01-checkout",
// "workshops/checkout", or a track name, which means its next open exercise.
func (c *Catalog) find(name string, s *State) (*Exercise, error) {
	name = strings.Trim(name, "/")
	for _, t := range c.Tracks {
		if t.ID == name {
			return nextOpen(t, s), nil
		}
	}
	var found []*Exercise
	for _, e := range c.all() {
		short := numberPrefix.ReplaceAllString(e.Slug, "")
		if slices.Contains([]string{e.Slug, short, e.ID(), e.Track.ID + "/" + short}, name) {
			found = append(found, e)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("there is no track or exercise called %q; `list` shows them all", name)
	case 1:
		return found[0], nil
	}
	ids := make([]string, len(found))
	for i, e := range found {
		ids[i] = e.ID()
	}
	return nil, fmt.Errorf("%q could mean %s; use the full name", name, strings.Join(ids, " or "))
}

// nextOpen is the first unfinished exercise, or the first one when all are done.
func nextOpen(t *Track, s *State) *Exercise {
	for _, e := range t.Exercises {
		if !s.settled(e) {
			return e
		}
	}
	return t.Exercises[0]
}

// next is the exercise after e, crossing into the following track. It is nil
// after the very last one.
func (c *Catalog) next(e *Exercise) *Exercise {
	all := c.all()
	i := slices.Index(all, e)
	if i < 0 || i+1 == len(all) {
		return nil
	}
	return all[i+1]
}

// findRoot walks up from dir to the folder that contains exercises/.
func findRoot(dir string) (string, error) {
	for at := dir; ; {
		found, err := filepath.Glob(filepath.Join(at, "exercises", "*", "track.json"))
		if err == nil && len(found) > 0 {
			return at, nil
		}
		up := filepath.Dir(at)
		if up == at {
			return "", errors.New("can't find the exercises folder; run this from inside the practice folder")
		}
		at = up
	}
}

func listFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		files = append(files, rel)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // a step may leave out starter/ or reference/
	}
	return files, err
}
