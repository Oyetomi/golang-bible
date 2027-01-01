package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// State tracks reader progress inside <work>/.dojo/state.json.
type State struct {
	Current string               `json:"current,omitempty"`
	Done    map[string]time.Time `json:"done,omitempty"`
	Filled  map[string]bool      `json:"filled,omitempty"`
	Hints   map[string]int       `json:"hints,omitempty"`
	Flags   map[string]string    `json:"flags,omitempty"`
	Pairing bool                 `json:"pairing,omitempty"` // keep the assistant's brief up to date
	Agent   string               `json:"agent,omitempty"`   // the assistant used last
}

func (s *State) done(e *Exercise) bool    { return !s.Done[e.ID()].IsZero() }
func (s *State) settled(e *Exercise) bool { return s.done(e) || s.Filled[e.ID()] }

// Workspace manages the reader's editable Go directory without touching the bible repo.
type Workspace struct {
	Root string
}

func (w Workspace) moduleDir(e *Exercise) string {
	if e.Track.Kind == kindLab {
		return filepath.Join(w.Root, e.Track.ID, e.Slug)
	}
	return filepath.Join(w.Root, e.Track.ID)
}

func (w Workspace) dir(e *Exercise) string {
	if e.Track.Kind == kindProject || e.Track.Kind == kindLab {
		return w.moduleDir(e)
	}
	return filepath.Join(w.moduleDir(e), e.Slug)
}

func (w Workspace) meta(parts ...string) string {
	return filepath.Join(append([]string{w.Root, ".dojo"}, parts...)...)
}

func (w Workspace) snapshotDir(e *Exercise) string {
	return w.meta("start", e.Track.ID, e.Slug)
}

func (w Workspace) loadState() (*State, error) {
	st := &State{
		Done:   map[string]time.Time{},
		Filled: map[string]bool{},
		Hints:  map[string]int{},
		Flags:  map[string]string{},
	}
	data, err := os.ReadFile(w.meta("state.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("reading state.json: %w", err)
	}
	if st.Done == nil {
		st.Done = map[string]time.Time{}
	}
	if st.Filled == nil {
		st.Filled = map[string]bool{}
	}
	if st.Hints == nil {
		st.Hints = map[string]int{}
	}
	if st.Flags == nil {
		st.Flags = map[string]string{}
	}
	return st, nil
}

// saveState keeps what another dojo has finished in the meantime: the reader may
// have one open in the editor and one in the browser. Nothing in here ever goes
// from finished back to unfinished, so taking both is safe.
func (w Workspace) saveState(st *State) error {
	if disk, err := w.loadState(); err == nil {
		for id, at := range disk.Done {
			if st.Done[id].IsZero() {
				st.Done[id] = at
			}
		}
		for id, n := range disk.Hints {
			st.Hints[id] = max(st.Hints[id], n)
		}
		for id, flag := range disk.Flags {
			st.Flags[id] = flag
		}
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	// Written next to it and then renamed, so nobody reads half a file.
	file := w.meta("state.json")
	next := fmt.Sprintf("%s.%d", file, os.Getpid())
	if err := writeFile(next, append(data, '\n')); err != nil {
		return err
	}
	return os.Rename(next, file)
}

// prepare scaffolds an exercise into the workspace and returns FileStats
// for all newly created/updated editable files plus any backup path if user code was replaced.
func (w Workspace) prepare(e *Exercise) (stats []FileStat, backupPath string, err error) {
	if e.Track.Kind == kindLab {
		return w.prepareLab(e)
	}
	alreadyPrepared := exists(w.snapshotDir(e)) && exists(w.dir(e))
	if alreadyPrepared {
		_, err := w.syncTests(e)
		return nil, "", err
	}

	// Copy track-level go.mod/go.sum for kindExercises tracks.
	for _, name := range []string{"go.mod", "go.sum"} {
		src := filepath.Join(e.Track.Dir, name)
		dst := filepath.Join(w.moduleDir(e), name)
		if err := copyFile(dst, src, false); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, "", err
		}
	}

	// Capture before-state of affected files so we can render git diff --stat accurately.
	before := map[string]string{}
	capture := func(rel string) {
		rel = filepath.ToSlash(rel)
		if _, ok := before[rel]; ok {
			return
		}
		if b, rerr := os.ReadFile(filepath.Join(w.dir(e), filepath.FromSlash(rel))); rerr == nil {
			before[rel] = string(b)
		} else {
			before[rel] = ""
		}
	}
	givenNames, err := listFiles(e.givenDir())
	if err != nil {
		return nil, "", err
	}
	starterNames, err := listFiles(e.starterDir())
	if err != nil {
		return nil, "", err
	}
	for _, name := range givenNames {
		capture(name)
	}
	for _, name := range starterNames {
		capture(name)
	}
	for _, name := range e.Remove {
		capture(name)
	}

	if backupPath, err = w.applyGivenAndRemove(e, givenNames); err != nil {
		return nil, backupPath, err
	}
	if err := copyTree(w.dir(e), e.starterDir(), false); err != nil {
		return nil, backupPath, err
	}
	if err := copyTree(w.dir(e), e.testsDir(), true); err != nil {
		return nil, backupPath, err
	}
	if _, err := w.syncTests(e); err != nil {
		return nil, backupPath, err
	}
	if err := copyTree(w.snapshotDir(e), w.dir(e), true); err != nil {
		return nil, backupPath, err
	}

	// Compute diff stats for user-facing files (exclude *_test.go and go.sum noise unless nothing else changed).
	var touched []string
	seen := map[string]bool{}
	for k := range before {
		if isReaderCode(k) && !seen[k] {
			seen[k] = true
			touched = append(touched, k)
		}
	}
	slices.Sort(touched)
	for _, rel := range touched {
		afterBytes, rerr := os.ReadFile(filepath.Join(w.dir(e), filepath.FromSlash(rel)))
		after := ""
		removed := false
		if rerr != nil {
			removed = true
		} else {
			after = string(afterBytes)
		}
		add, del := computeLineStats(before[rel], after)
		stats = append(stats, FileStat{
			Path:      rel,
			Added:     add,
			Deleted:   del,
			Removed:   removed,
			Unchanged: add == 0 && del == 0,
		})
	}
	return stats, backupPath, nil
}

func (w Workspace) prepareLab(e *Exercise) ([]FileStat, string, error) {
	dir := w.dir(e)
	mainPath := filepath.Join(dir, "main.go")
	if exists(w.snapshotDir(e)) && exists(mainPath) {
		return nil, "", nil
	}
	modPath := filepath.Join(dir, "go.mod")
	if !exists(modPath) {
		if err := writeFile(modPath, []byte("module lab\n\ngo 1.27\n")); err != nil {
			return nil, "", err
		}
	}
	before := ""
	if b, err := os.ReadFile(mainPath); err == nil {
		before = string(b)
	}
	starter := e.LabStarter
	if !strings.HasSuffix(starter, "\n") {
		starter += "\n"
	}
	if !exists(mainPath) {
		if err := writeFile(mainPath, []byte(starter)); err != nil {
			return nil, "", err
		}
	}
	if err := writeFile(filepath.Join(w.snapshotDir(e), "main.go"), []byte(starter)); err != nil {
		return nil, "", err
	}
	add, del := computeLineStats(before, starter)
	return []FileStat{{
		Path:      filepath.ToSlash(filepath.Join(e.Track.ID, e.Slug, "main.go")),
		Added:     add,
		Deleted:   del,
		Unchanged: add == 0 && del == 0,
	}}, "", nil
}

func (w Workspace) applyGivenAndRemove(e *Exercise, givenNames []string) (string, error) {
	needsBackup := false
	for _, name := range givenNames {
		same, err := sameFile(filepath.Join(w.dir(e), name), filepath.Join(e.givenDir(), name))
		if err != nil {
			return "", err
		}
		if !same && isReaderCode(name) {
			needsBackup = true
		}
	}
	for _, name := range e.Remove {
		if exists(filepath.Join(w.dir(e), filepath.FromSlash(name))) && isReaderCode(name) {
			needsBackup = true
		}
	}
	var saved string
	if needsBackup {
		var err error
		if saved, err = w.backup(e); err != nil {
			return "", err
		}
	}
	for _, name := range e.Remove {
		if !filepath.IsLocal(name) {
			return saved, fmt.Errorf("%s: remove path %q is outside project", e.ID(), name)
		}
		if err := os.Remove(filepath.Join(w.dir(e), filepath.FromSlash(name))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return saved, err
		}
	}
	return saved, copyTree(w.dir(e), e.givenDir(), true)
}

// syncTests ensures all active acceptance tests match their unmodified originals.
func (w Workspace) syncTests(e *Exercise) ([]string, error) {
	if e.Track.Kind == kindLab {
		return nil, nil
	}
	tests, err := e.acceptance()
	if err != nil {
		return nil, err
	}
	var restored []string
	var backedUp bool
	for name, src := range tests {
		dst := filepath.Join(w.dir(e), name)
		same, err := sameFile(dst, src)
		if err != nil {
			return nil, err
		}
		if same {
			continue
		}
		if exists(dst) {
			if !backedUp {
				if _, err := w.backup(e); err != nil {
					return nil, err
				}
				backedUp = true
			}
			restored = append(restored, filepath.ToSlash(name))
		}
		if err := copyFile(dst, src, true); err != nil {
			return nil, err
		}
	}
	slices.Sort(restored)
	return restored, nil
}

// catchUp applies reference solutions for every earlier step of a project track up to e.
func (w Workspace) catchUp(e *Exercise) (string, error) {
	if e.Track.Kind != kindProject {
		return "", nil
	}
	var saved string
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
		for _, name := range step.Remove {
			_ = os.Remove(filepath.Join(w.dir(step), filepath.FromSlash(name)))
		}
		if err := copyTree(w.dir(step), step.givenDir(), true); err != nil {
			return saved, err
		}
		if err := copyTree(w.dir(step), step.starterDir(), false); err != nil {
			return saved, err
		}
		if err := copyTree(w.dir(step), step.testsDir(), true); err != nil {
			return saved, err
		}
		if err := copyTree(w.dir(step), step.referenceDir(), true); err != nil {
			return saved, err
		}
		if err := copyTree(w.snapshotDir(step), w.dir(step), true); err != nil {
			return saved, err
		}
	}
	return saved, nil
}

// solve copies the reference solution into the workspace after backing up reader code.
func (w Workspace) solve(e *Exercise) ([]FileStat, string, error) {
	if !e.hasReference() {
		return nil, "", errors.New("this exercise has no reference solution yet; use `h` for hints")
	}
	saved, err := w.backup(e)
	if err != nil {
		return nil, "", err
	}
	if e.Track.Kind == kindLab {
		dst := filepath.Join(w.dir(e), "main.go")
		before := ""
		if b, rerr := os.ReadFile(dst); rerr == nil {
			before = string(b)
		}
		after := e.LabReference
		if !strings.HasSuffix(after, "\n") {
			after += "\n"
		}
		if err := writeFile(dst, []byte(after)); err != nil {
			return nil, saved, err
		}
		add, del := computeLineStats(before, after)
		return []FileStat{{
			Path:      filepath.ToSlash(filepath.Join(e.Track.ID, e.Slug, "main.go")),
			Added:     add,
			Deleted:   del,
			Unchanged: add == 0 && del == 0,
		}}, saved, nil
	}
	names, err := listFiles(e.referenceDir())
	if err != nil {
		return nil, saved, err
	}
	var stats []FileStat
	for _, name := range names {
		dst := filepath.Join(w.dir(e), name)
		src := filepath.Join(e.referenceDir(), name)
		before := ""
		if b, rerr := os.ReadFile(dst); rerr == nil {
			before = string(b)
		}
		afterBytes, err := os.ReadFile(src)
		if err != nil {
			return nil, saved, err
		}
		if err := writeFile(dst, afterBytes); err != nil {
			return nil, saved, err
		}
		add, del := computeLineStats(before, string(afterBytes))
		stats = append(stats, FileStat{
			Path:      filepath.ToSlash(name),
			Added:     add,
			Deleted:   del,
			Unchanged: add == 0 && del == 0,
		})
	}
	return stats, saved, nil
}

// reset restores the exercise to its initial starter snapshot after backing up reader code.
func (w Workspace) reset(e *Exercise) (string, error) {
	saved, err := w.backup(e)
	if err != nil {
		return "", err
	}
	if e.Track.Kind == kindLab {
		starter := e.LabStarter
		if !strings.HasSuffix(starter, "\n") {
			starter += "\n"
		}
		return saved, writeFile(filepath.Join(w.dir(e), "main.go"), []byte(starter))
	}
	if exists(w.snapshotDir(e)) {
		if err := copyTree(w.dir(e), w.snapshotDir(e), true); err != nil {
			return saved, err
		}
		_, err = w.syncTests(e)
		return saved, err
	}
	_, _, err = w.prepare(e)
	return saved, err
}

func (w Workspace) backup(e *Exercise) (string, error) {
	if !exists(w.dir(e)) {
		return "", nil
	}
	stamp := time.Now().Format("20060102-150405.000")
	dst := w.meta("backups", stamp+"-"+e.Track.ID+"-"+e.Slug)
	if err := copyTree(dst, w.dir(e), true); err != nil {
		return "", err
	}
	return dst, nil
}

func isReaderCode(name string) bool {
	ext := filepath.Ext(name)
	return !strings.HasSuffix(name, "_test.go") && ext != ".mod" && ext != ".sum"
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func listFiles(dir string) ([]string, error) {
	if !exists(dir) {
		return nil, nil
	}
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Name() == ".DS_Store" || slices.Contains(pairFiles, d.Name()) {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		out = append(out, rel)
		return nil
	})
	slices.Sort(out)
	return out, err
}

func sameFile(aPath, bPath string) (bool, error) {
	a, err := os.ReadFile(aPath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(bPath)
	if err != nil {
		return false, err
	}
	return bytes.Equal(a, b), nil
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func copyFile(dst, src string, overwrite bool) error {
	if !overwrite && exists(dst) {
		return nil
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return writeFile(dst, data)
}

func copyTree(dstRoot, srcRoot string, overwrite bool) error {
	names, err := listFiles(srcRoot)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := copyFile(filepath.Join(dstRoot, name), filepath.Join(srcRoot, name), overwrite); err != nil {
			return err
		}
	}
	return nil
}
