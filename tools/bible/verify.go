package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// verifyAll is for maintainers and CI. It walks every exercise the way a reader
// does, using the same workspace code, and checks that:
//
//   - the starter compiles, fails at least one rule, and doesn't panic;
//   - the reference passes under the race detector, on one CPU and on several;
//   - the text is complete and the lesson exists.
//
// args limits it to a track ("basics") or to the steps of one chapter
// ("disputes/03"). Without that, everything is checked. "-share 3/10" takes the
// third of ten shares, so that ten machines can divide the work.
func verifyAll(ctx context.Context, c *Catalog, root string, args []string, out io.Writer) error {
	only, share, err := cutShare(args)
	if err != nil {
		return err
	}
	lessons, err := loadLessons(filepath.Join(root, "content", "_manifest.json"))
	if err != nil {
		return err
	}
	type job struct {
		part     part
		problems []error
	}
	var parts []part
	for _, t := range c.Tracks {
		for _, part := range t.parts() {
			if len(only) == 0 || slices.ContainsFunc(only, func(name string) bool { return part.is(name) }) {
				parts = append(parts, part)
			}
		}
	}
	if len(parts) == 0 {
		return fmt.Errorf("there is no track or chapter called %s", strings.Join(only, ", "))
	}
	var jobs []*job
	for _, part := range share.of(parts) {
		jobs = append(jobs, &job{part: part})
	}
	if len(jobs) == 0 {
		fmt.Fprintln(out, "There's nothing to check in this share.")
	}
	var wg sync.WaitGroup
	var printing sync.Mutex
	slots := make(chan struct{}, 3) // go test already uses every CPU
	for _, j := range jobs {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			started := time.Now()
			j.problems = verifyPart(ctx, j.part, lessons)
			printing.Lock()
			defer printing.Unlock()
			fmt.Fprintf(out, "  %s: %d steps, %d problems, %s\n", j.part.name(), len(j.part), len(j.problems), time.Since(started).Round(time.Second))
		})
	}
	wg.Wait()
	bad := 0
	for _, t := range c.Tracks {
		steps, failed := 0, false
		for _, j := range jobs {
			if j.part[0].Track != t {
				continue
			}
			steps += len(j.part)
			for _, p := range j.problems {
				bad++
				failed = true
				fmt.Fprintf(out, "✗ %v\n", p)
			}
		}
		if steps > 0 && !failed {
			fmt.Fprintf(out, "✓ %s: %d starters fail readably, %d references pass with -race on one CPU and several\n", t.ID, steps, steps)
		}
	}
	if bad > 0 {
		return fmt.Errorf("%d problems", bad)
	}
	return nil
}

// loadLessons returns the book's chapter links, or nil outside the repository.
func loadLessons(manifest string) (map[string]bool, error) {
	data, err := os.ReadFile(manifest)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var chapters []struct{ Href string }
	if err := json.Unmarshal(data, &chapters); err != nil {
		return nil, err
	}
	lessons := map[string]bool{}
	for _, ch := range chapters {
		lessons[ch.Href] = true
	}
	return lessons, nil
}

// A part is a group of exercises that can be checked apart from the others: a
// whole track, or the steps of one chapter in a long project.
type part []*Exercise

var chapterNumber = regexp.MustCompile(`^(\d+)-\d+-`)

// chapter is "02" for the step 02-1-the-contract, and empty in a track whose
// steps don't name a chapter.
func (e *Exercise) chapter() string {
	if m := chapterNumber.FindStringSubmatch(e.Slug); m != nil {
		return m[1]
	}
	return ""
}

func (t *Track) parts() []part {
	var all []part
	for _, e := range t.Exercises {
		if n := len(all); n > 0 && all[n-1][0].chapter() == e.chapter() {
			all[n-1] = append(all[n-1], e)
			continue
		}
		all = append(all, part{e})
	}
	return all
}

// name is "basics" for a whole track, and "disputes/03" for one chapter.
func (p part) name() string {
	if c := p[0].chapter(); c != "" {
		return p[0].Track.ID + "/" + c
	}
	return p[0].Track.ID
}

func (p part) is(name string) bool {
	return name == p[0].Track.ID || name == p.name()
}

// A share is the work of one machine: {3, 10} is the third of ten.
type share struct{ n, all int }

// of deals the parts out like cards. In a long project, late chapters take much
// longer than early ones, so neighbours have to go to different machines.
func (s share) of(parts []part) []part {
	var mine []part
	for i, p := range parts {
		if i%s.all == s.n-1 {
			mine = append(mine, p)
		}
	}
	return mine
}

// cutShare takes "-share 3/10" out of args.
func cutShare(args []string) (rest []string, s share, err error) {
	i := slices.Index(args, "-share")
	if i < 0 {
		return args, share{1, 1}, nil
	}
	if i+1 < len(args) {
		n, all, _ := strings.Cut(args[i+1], "/")
		s.n, _ = strconv.Atoi(n)
		s.all, _ = strconv.Atoi(all)
	}
	if s.n < 1 || s.n > s.all {
		return nil, s, errors.New("-share needs a number such as 3/10, for the third of ten shares")
	}
	return slices.Delete(slices.Clone(args), i, i+2), s, nil
}

func verifyPart(ctx context.Context, p part, lessons map[string]bool) []error {
	t := p[0].Track
	var problems []error
	for _, e := range p {
		problems = append(problems, checkText(e, lessons)...)
	}
	dir, err := os.MkdirTemp("", "bible-verify-")
	if err != nil {
		return append(problems, err)
	}
	defer os.RemoveAll(dir)
	w := Workspace{Root: dir}
	if t.Kind == kindProject {
		// Each step must work on top of the previous reference, so go in order.
		if _, err := w.catchUp(p[0]); err != nil {
			return append(problems, err)
		}
		for _, e := range p {
			problems = append(problems, verifyGroup(ctx, w, []*Exercise{e})...)
		}
		return problems
	}
	// Separate packages can share one `go test`, which runs them in parallel.
	return append(problems, verifyGroup(ctx, w, p)...)
}

func checkText(e *Exercise, lessons map[string]bool) []error {
	var problems []error
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("%s: "+format, append([]any{e.ID()}, args...)...))
	}
	if e.Title == "" || e.Task == "" || e.Explain == "" {
		add("title, task and explain are all required")
	}
	if len(e.Hints) < 2 {
		add("needs at least two hints, from a nudge to nearly the answer")
	}
	path, _, _ := strings.Cut(e.Lesson, "#")
	if lessons != nil && !lessons[path] {
		add("lesson %q is not a chapter", e.Lesson)
	}
	references, err := listFiles(e.reference())
	if err != nil {
		add("%v", err)
	}
	if len(e.Edit) == 0 {
		add("edit must name the files to change")
	}
	for _, name := range e.Edit {
		if !slices.Contains(references, filepath.FromSlash(name)) {
			add("edit names %s, which the reference doesn't contain", name)
		}
	}
	// before maps each file that the reader has when this step starts to the
	// step that brought it.
	before := map[string]string{}
	each := func(step *Exercise, folder string, do func(name string)) {
		names, err := listFiles(folder)
		if err != nil {
			add("%v", err)
		}
		for _, name := range names {
			do(name)
		}
	}
	for _, step := range e.upTo() {
		for _, name := range step.Remove {
			name = filepath.FromSlash(name)
			if _, found := before[name]; !found && step == e {
				add("remove names %s, which no earlier step has", name)
			}
			delete(before, name)
		}
		if step == e {
			break
		}
		for _, folder := range []string{step.starter(), step.given(), step.tests(), step.reference()} {
			each(step, folder, func(name string) { before[name] = step.Slug })
		}
	}
	each(e, e.starter(), func(name string) {
		if step, found := before[name]; found {
			add("%s already exists in %s and would be skipped for the reader; put it in given/ to replace it", name, step)
		}
	})
	each(e, e.tests(), func(name string) {
		if step, found := before[name]; found && !strings.HasSuffix(name, "_test.go") {
			add("%s already exists in %s, and tests/ may only replace tests", name, step)
		}
	})
	if e.Track.Kind == kindExercises && (exists(e.given()) || len(e.Remove) > 0) {
		add("given and remove are only for projects")
	}
	return problems
}

func verifyGroup(ctx context.Context, w Workspace, group []*Exercise) []error {
	var problems []error
	for _, e := range group {
		if _, err := w.prepare(e); err != nil {
			return append(problems, fmt.Errorf("%s: %w", e.ID(), err))
		}
	}
	module := w.module(group[0])
	each := func(kind string, race bool, cpu string, judge func(*Report) error) {
		reports, order, err := goTestSaved(ctx, module, w.meta("bin", group[0].Track.ID), race, cpu)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %s: %w", group[0].ID(), kind, err))
			return
		}
		for _, e := range group {
			r := merge(reports, order)
			if e.Track.Kind == kindExercises {
				r = &Report{}
				for pkg, found := range reports {
					if strings.HasSuffix(pkg, "/"+e.Slug) {
						r = found
					}
				}
			}
			if err := judge(r); err != nil {
				problems = append(problems, fmt.Errorf("%s: %s %w", e.ID(), kind, err))
			}
		}
	}
	// Readers run with -race where the exercise asks for it, so check the same.
	race := slices.ContainsFunc(group, func(e *Exercise) bool { return e.Race })
	each("starter", race, "", func(r *Report) error {
		switch {
		case len(r.Build) > 0:
			return fmt.Errorf("doesn't compile:\n    %s", strings.Join(r.Build, "\n    "))
		case r.Panicked:
			return errors.New("panics; the reader's first run must show readable failures")
		case len(r.Rules) == 0:
			return errors.New("has no rules")
		case r.passed():
			return errors.New("already passes")
		}
		return nil
	})
	for _, e := range group {
		if err := copyTree(w.dir(e), e.reference(), true); err != nil {
			return append(problems, fmt.Errorf("%s: %w", e.ID(), err))
		}
	}
	each("reference", true, "1,4", func(r *Report) error {
		if r.passed() {
			return nil
		}
		text := slices.Clone(r.Build)
		for _, rule := range r.Rules {
			if !rule.OK {
				text = append(text, rule.Name+": "+strings.Join(rule.Details, "; "))
			}
		}
		return fmt.Errorf("fails:\n    %s", strings.Join(text, "\n    "))
	})
	return problems
}
