package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// intentionalCompileFailLabs matches the 6 red-phase TDD / build-it starters
// whose objective is to define a missing type/function or refactor a signature.
var intentionalCompileFailLabs = map[string]bool{
	"part-1/01-go-fundamentals":              true,
	"part-1/05-generics":                     true,
	"part-1/10-test-driven-development":      true,
	"part-1/14-software-design-architecture": true,
	"part-2/04-time-clocks-timers":           true,
	"appendix/01-dsa-complexity-go-toolbox":  true,
}

func (a *App) cmdVerify(ctx context.Context, args []string) error {
	startersOnly := false
	refsOnly := false
	nativeOnly := false
	labsOnly := false
	var filters []string
	for _, arg := range args {
		switch arg {
		case "--starters-only":
			startersOnly = true
		case "--refs-only":
			refsOnly = true
		case "--native":
			nativeOnly = true
		case "--labs":
			labsOnly = true
		default:
			filters = append(filters, arg)
		}
	}

	var selected []*Track
	for _, t := range a.catalog.Tracks {
		if len(filters) == 0 && t.ID == "interview-core" {
			// interview-core mirrors 18 chapter labs already verified under labs-part-*.
			continue
		}
		if nativeOnly && t.Kind == kindLab {
			continue
		}
		if labsOnly && t.Kind != kindLab {
			continue
		}
		if len(filters) > 0 {
			matched := false
			for _, f := range filters {
				if t.ID == f || strings.HasPrefix(f, t.ID+"/") {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		selected = append(selected, t)
	}
	if len(selected) == 0 {
		return fmt.Errorf("no tracks matched %v", filters)
	}

	a.printf("\n%s  %s\n%s\n", a.p.brightCyan("GO DOJO"), a.p.bold("Full Catalog Verification"), a.p.longRule())
	a.printf("  %s %s\n\n", a.p.dim("Book:"), a.catalog.BibleRoot)

	started := time.Now()
	totalChecked := 0
	totalFailures := 0

	for _, t := range selected {
		var exercises []*Exercise
		for _, e := range t.Exercises {
			if len(filters) == 0 {
				exercises = append(exercises, e)
				continue
			}
			for _, f := range filters {
				if f == t.ID || f == e.ID() || strings.HasPrefix(e.ID(), f) {
					exercises = append(exercises, e)
					break
				}
			}
		}
		if len(exercises) == 0 {
			continue
		}

		var problems []string
		if t.Kind == kindLab {
			problems = verifyLabTrack(ctx, exercises, startersOnly, refsOnly)
		} else {
			problems = verifyNativeTrack(ctx, t, exercises, startersOnly, refsOnly)
		}
		totalChecked += len(exercises)
		if len(problems) == 0 {
			a.printf("  %s %-18s %3d/%-3d verified\n", a.p.green("✓"), t.ID, len(exercises), len(exercises))
		} else {
			totalFailures += len(problems)
			a.printf("  %s %-18s %d issue(s) across %d exercises:\n", a.p.red("✗"), t.ID, len(problems), len(exercises))
			for _, p := range problems {
				a.printf("      - %s\n", p)
			}
		}
	}

	elapsed := time.Since(started).Round(10 * time.Millisecond)
	a.printf("\n%s\n", a.p.longRule())
	if totalFailures > 0 {
		a.printf("%s  %d failure(s) across %d checked exercises (%s)\n", a.p.red("VERIFY FAILED"), totalFailures, totalChecked, elapsed)
		return fmt.Errorf("%d verification failure(s)", totalFailures)
	}
	a.printf("%s  %d exercises verified cleanly (%s)\n", a.p.brightGreen("VERIFY PASSED"), totalChecked, elapsed)
	return nil
}

var projectChapterRe = regexp.MustCompile(`^(\d+)-\d+-`)

func splitProjectGroups(exercises []*Exercise) [][]*Exercise {
	var groups [][]*Exercise
	lastKey := ""
	for _, e := range exercises {
		key := ""
		if m := projectChapterRe.FindStringSubmatch(e.Slug); m != nil {
			key = m[1]
		}
		if len(groups) == 0 || key != lastKey {
			groups = append(groups, []*Exercise{e})
			lastKey = key
		} else {
			groups[len(groups)-1] = append(groups[len(groups)-1], e)
		}
	}
	return groups
}

func verifyNativeTrack(ctx context.Context, t *Track, exercises []*Exercise, startersOnly, refsOnly bool) []string {
	tmpRoot, err := os.MkdirTemp("", "dojo-verify-native-*")
	if err != nil {
		return []string{err.Error()}
	}
	defer os.RemoveAll(tmpRoot)

	if t.Kind == kindProject {
		groups := splitProjectGroups(exercises)
		results := make([][]string, len(groups))
		var wg sync.WaitGroup
		slots := make(chan struct{}, 3)
		for gi, grp := range groups {
			wg.Add(1)
			go func(idx int, steps []*Exercise) {
				defer wg.Done()
				slots <- struct{}{}
				defer func() { <-slots }()

				grpRoot, err := os.MkdirTemp(tmpRoot, "proj-*")
				if err != nil {
					results[idx] = []string{err.Error()}
					return
				}
				w := Workspace{Root: grpRoot}
				if steps[0].Index > 0 {
					if _, err := w.catchUp(steps[0]); err != nil {
						results[idx] = []string{fmt.Sprintf("%s catch-up failed: %v", steps[0].ID(), err)}
						return
					}
				}
				var probs []string
				for _, e := range steps {
					if _, _, err := w.prepare(e); err != nil {
						probs = append(probs, fmt.Sprintf("%s prepare: %v", e.ID(), err))
						results[idx] = probs
						return
					}
					if !refsOnly {
						res, err := runExerciseTests(ctx, w.moduleDir(e), "./...", e.Race, true, nil)
						if err != nil {
							probs = append(probs, fmt.Sprintf("%s starter error: %v", e.ID(), err))
						} else if len(res.Build) > 0 {
							probs = append(probs, fmt.Sprintf("%s starter failed to compile: %s", e.ID(), strings.Join(res.Build, " | ")))
						} else if res.Panicked {
							probs = append(probs, fmt.Sprintf("%s starter panicked", e.ID()))
						} else if len(res.Rules) == 0 {
							probs = append(probs, fmt.Sprintf("%s starter produced 0 rules", e.ID()))
						} else if res.passed() {
							probs = append(probs, fmt.Sprintf("%s starter already passed", e.ID()))
						}
					}
					if _, _, err := w.solve(e); err != nil {
						probs = append(probs, fmt.Sprintf("%s solve: %v", e.ID(), err))
						results[idx] = probs
						return
					}
					if !startersOnly {
						res, err := runExerciseTests(ctx, w.moduleDir(e), "./...", true, true, nil)
						if err != nil {
							probs = append(probs, fmt.Sprintf("%s reference error: %v", e.ID(), err))
						} else if !res.passed() {
							probs = append(probs, fmt.Sprintf("%s reference failed (%d/%d passed, build=%d, race=%v, panic=%v): %s",
								e.ID(), res.held(), len(res.Rules), len(res.Build), res.Raced, res.Panicked, summarizeFailedRules(res)))
						}
					}
				}
				results[idx] = probs
			}(gi, grp)
		}
		wg.Wait()
		var problems []string
		for _, r := range results {
			problems = append(problems, r...)
		}
		return problems
	}

	// kindExercises: verify each exercise independently (bounded concurrency of 3).
	type result struct {
		idx      int
		problems []string
	}
	results := make([]result, len(exercises))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 3)
	for i, e := range exercises {
		wg.Add(1)
		go func(idx int, ex *Exercise) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()

			exRoot, err := os.MkdirTemp(tmpRoot, "ex-*")
			if err != nil {
				results[idx] = result{idx: idx, problems: []string{err.Error()}}
				return
			}
			ew := Workspace{Root: exRoot}
			var probs []string
			if _, _, err := ew.prepare(ex); err != nil {
				probs = append(probs, fmt.Sprintf("%s prepare: %v", ex.ID(), err))
				results[idx] = result{idx: idx, problems: probs}
				return
			}
			target := "./" + ex.Slug
			if !refsOnly {
				res, err := runExerciseTests(ctx, ew.moduleDir(ex), target, ex.Race, true, nil)
				if err != nil {
					probs = append(probs, fmt.Sprintf("%s starter error: %v", ex.ID(), err))
				} else if len(res.Build) > 0 {
					probs = append(probs, fmt.Sprintf("%s starter compile error: %s", ex.ID(), strings.Join(res.Build, " | ")))
				} else if res.Panicked {
					probs = append(probs, fmt.Sprintf("%s starter panicked", ex.ID()))
				} else if len(res.Rules) == 0 {
					probs = append(probs, fmt.Sprintf("%s starter produced 0 rules", ex.ID()))
				} else if res.passed() {
					probs = append(probs, fmt.Sprintf("%s starter already passed", ex.ID()))
				}
			}
			if !startersOnly {
				if _, _, err := ew.solve(ex); err != nil {
					probs = append(probs, fmt.Sprintf("%s solve: %v", ex.ID(), err))
				} else {
					res, err := runExerciseTests(ctx, ew.moduleDir(ex), target, true, true, nil)
					if err != nil {
						probs = append(probs, fmt.Sprintf("%s reference error: %v", ex.ID(), err))
					} else if !res.passed() {
						probs = append(probs, fmt.Sprintf("%s reference failed (%d/%d passed, build=%d, race=%v): %s",
							ex.ID(), res.held(), len(res.Rules), len(res.Build), res.Raced, summarizeFailedRules(res)))
					}
				}
			}
			results[idx] = result{idx: idx, problems: probs}
		}(i, e)
	}
	wg.Wait()

	var problems []string
	for _, r := range results {
		problems = append(problems, r.problems...)
	}
	return problems
}

func verifyLabTrack(ctx context.Context, exercises []*Exercise, startersOnly, refsOnly bool) []string {
	tmpRoot, err := os.MkdirTemp("", "dojo-verify-labs-*")
	if err != nil {
		return []string{err.Error()}
	}
	defer os.RemoveAll(tmpRoot)

	type result struct {
		problems []string
	}
	results := make([]result, len(exercises))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)

	for i, e := range exercises {
		wg.Add(1)
		go func(idx int, ex *Exercise) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()

			exRoot, err := os.MkdirTemp(tmpRoot, "lab-*")
			if err != nil {
				results[idx] = result{problems: []string{err.Error()}}
				return
			}
			w := Workspace{Root: exRoot}
			var probs []string

			if _, _, err := w.prepare(ex); err != nil {
				probs = append(probs, fmt.Sprintf("%s prepare: %v", ex.ID(), err))
				results[idx] = result{problems: probs}
				return
			}

			if !refsOnly {
				res, err := runLabProgram(ctx, w.dir(ex), ex.LabExpect, ex.Race, nil)
				if err != nil {
					probs = append(probs, fmt.Sprintf("%s starter error/timeout: %v", ex.ID(), err))
				} else if len(res.Build) > 0 {
					if !intentionalCompileFailLabs[ex.LabRel] {
						probs = append(probs, fmt.Sprintf("%s starter unexpected compile error: %s", ex.ID(), strings.Join(res.Build, " | ")))
					}
				} else if res.passed() {
					probs = append(probs, fmt.Sprintf("%s starter already passed (earned %q)", ex.ID(), ex.LabExpect))
				}
			}

			if !startersOnly {
				if !ex.hasReference() {
					probs = append(probs, fmt.Sprintf("%s missing embedded reference solution (%s)", ex.ID(), ex.LabRel))
				} else {
					if _, _, err := w.solve(ex); err != nil {
						probs = append(probs, fmt.Sprintf("%s solve: %v", ex.ID(), err))
					} else {
						// Verify every lab solution passes cleanly WITH -race enabled.
						res, err := runLabProgram(ctx, w.dir(ex), ex.LabExpect, true, nil)
						if err != nil {
							probs = append(probs, fmt.Sprintf("%s reference error/timeout: %v", ex.ID(), err))
						} else if !res.passed() {
							probs = append(probs, fmt.Sprintf("%s reference failed (%d/%d passed, build=%d, race=%v, panic=%v): %s",
								ex.ID(), res.held(), len(res.Rules), len(res.Build), res.Raced, res.Panicked, summarizeFailedRules(res)))
						}
					}
				}
			}

			results[idx] = result{problems: probs}
		}(i, e)
	}
	wg.Wait()

	var problems []string
	for _, r := range results {
		problems = append(problems, r.problems...)
	}
	return problems
}

func summarizeFailedRules(res *CheckResult) string {
	var parts []string
	if len(res.Build) > 0 {
		parts = append(parts, "build: "+strings.Join(res.Build[:min(len(res.Build), 3)], " ; "))
	}
	for _, r := range res.Rules {
		if !r.OK {
			msg := r.Name
			if len(r.Details) > 0 {
				msg += " (" + strings.Join(r.Details[:min(len(r.Details), 2)], "; ") + ")"
			}
			parts = append(parts, msg)
			if len(parts) >= 3 {
				break
			}
		}
	}
	if len(parts) == 0 && len(res.ExtraLog) > 0 {
		parts = append(parts, strings.Join(res.ExtraLog[:min(len(res.ExtraLog), 3)], " ; "))
	}
	return strings.Join(parts, " | ")
}
