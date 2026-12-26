package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	site       = "https://golangbible.dev"
	oldestGo   = "go1.27"
	wrapColumn = 88
)

type style struct{ color bool }

func (s style) paint(code, text string) string {
	if !s.color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}
func (s style) bold(t string) string  { return s.paint("1", t) }
func (s style) dim(t string) string   { return s.paint("2", t) }
func (s style) red(t string) string   { return s.paint("31", t) }
func (s style) green(t string) string { return s.paint("32", t) }

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func trimLine(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (a *App) printf(format string, args ...any) { fmt.Fprintf(a.out, format, args...) }

// rel shortens a path for display when it is below the current folder.
func (a *App) rel(path string) string {
	cwd, err := os.Getwd()
	if err != nil {
		return path
	}
	if rel, err := filepath.Rel(cwd, path); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	return path
}

func (a *App) heading(e *Exercise) {
	word := "exercise"
	if e.Track.Kind == kindProject {
		word = "step"
	}
	a.printf("\n%s\n", a.style.bold(fmt.Sprintf("%s · %s %d of %d · %s", e.Track.Title, word, e.Index+1, len(e.Track.Exercises), e.Title)))
}

func (a *App) brief(e *Exercise) {
	a.heading(e)
	a.printf("\n%s\n", wrap(e.Task, wrapColumn))
	if e.Example != "" {
		a.printf("\n%s\n", wrap("Example: "+e.Example, wrapColumn))
	}
	a.printf("\n")
	for _, name := range e.Edit {
		a.printf("  Edit    %s\n", a.rel(filepath.Join(a.work.dir(e), name)))
	}
	given, _ := listFiles(e.given()) // prepare has just read the same folder
	for _, name := range given {
		if isTheirs(name) && !slices.Contains(e.Edit, filepath.ToSlash(name)) {
			a.printf("  Given   %s\n", a.rel(filepath.Join(a.work.dir(e), name)))
		}
	}
	a.printf("  Lesson  %s%s\n", site, e.Lesson)
	a.printf("  Check   run\n")
}

func (a *App) report(r *Report, took time.Duration) {
	if len(r.Build) > 0 {
		a.printf("\n%s\n", a.style.red("Your code doesn't compile yet, so no rule could be checked:"))
		for _, line := range r.Build {
			a.printf("  %s\n", line)
		}
		return
	}
	a.printf("\n")
	for _, rule := range r.Rules {
		if rule.OK {
			a.printf("  %s %s\n", a.style.green("✓"), rule.Name)
			continue
		}
		a.printf("  %s %s\n", a.style.red("✗"), rule.Name)
		for _, line := range rule.Details {
			a.printf("      %s\n", line)
		}
	}
	if r.passed() {
		a.printf("\n%s %s\n", a.style.green(fmt.Sprintf("All %d rules hold.", len(r.Rules))), a.style.dim(took.Round(10*time.Millisecond).String()))
		return
	}
	a.printf("\n%d of %d rules hold.\n", r.held(), len(r.Rules))
	if r.Panicked {
		a.printf("%s\n", a.style.dim("The program panicked, so later rules were not checked."))
	}
}

func (a *App) list() error {
	for _, t := range a.catalog.Tracks {
		a.printf("\n%s  %s\n%s\n", a.style.bold(t.Title), a.style.dim(t.ID), wrap(t.About, wrapColumn))
		for _, e := range t.Exercises {
			mark := "·"
			if a.state.done(e) {
				mark = a.style.green("✓")
			} else if a.state.Filled[e.ID()] {
				mark = "○"
			}
			here := ""
			if a.state.Current == e.ID() {
				here = a.style.bold("  ← you are here")
			}
			a.printf("  %s %-26s %s%s\n", mark, e.Slug, e.Title, here)
		}
	}
	a.printf("\n%s\n", a.style.dim("✓ finished   ○ filled in from the reference   · open"))
	return nil
}

func (a *App) progress() error {
	done, all := 0, 0
	for _, t := range a.catalog.Tracks {
		n := 0
		for _, e := range t.Exercises {
			if a.state.done(e) {
				n++
			}
		}
		const width = 24
		filled := n * width / len(t.Exercises)
		a.printf("%-22s %s%s %d of %d\n", t.Title, strings.Repeat("█", filled), strings.Repeat("░", width-filled), n, len(t.Exercises))
		done, all = done+n, all+len(t.Exercises)
	}
	a.printf("\n%d of %d finished. A finished exercise means its rules held once, not that you'll remember it next month.\n", done, all)
	return nil
}

// doctor checks the tools the exercises use and says how to fix what's missing.
func (a *App) doctor(ctx context.Context) error {
	healthy := true
	say := func(ok bool, good, bad string) {
		if ok {
			a.printf("  %s %s\n", a.style.green("✓"), good)
			return
		}
		healthy = false
		a.printf("  %s %s\n", a.style.red("✗"), bad)
	}
	out, err := exec.CommandContext(ctx, "go", "env", "GOVERSION").Output()
	have := strings.TrimSpace(string(out))
	say(err == nil && version.Compare(have, oldestGo) >= 0, have+" is new enough",
		fmt.Sprintf("Go %s or newer is needed, found %s. Install it from https://go.dev/dl/", strings.TrimPrefix(oldestGo, "go"), cmp.Or(have, "none")))

	probe := a.work.meta("probe")
	err = errors.Join(writeFile(probe, nil), os.Remove(probe))
	say(err == nil, "your work can be saved in "+a.work.Root, fmt.Sprintf("can't write to %s: %v", a.work.Root, err))

	race, err := raceWorks(ctx)
	say(race, "the race detector works", fmt.Sprintf("the race detector doesn't run here, and some exercises need it. On Linux and Windows it needs a C compiler such as gcc. (%v)", err))
	if !healthy {
		return errors.New("fix the lines marked ✗, then run doctor again")
	}
	return nil
}

func raceWorks(ctx context.Context) (bool, error) {
	dir, err := os.MkdirTemp("", "bible-race-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	if err := errors.Join(
		writeFile(filepath.Join(dir, "go.mod"), []byte("module probe\n\ngo 1.27\n")),
		writeFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n")),
	); err != nil {
		return false, err
	}
	cmd := exec.CommandContext(ctx, "go", "run", "-race", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		return false, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return true, nil
}

// wrap breaks text at spaces. Line breaks already in the text stay.
func wrap(text string, width int) string {
	var out strings.Builder
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			out.WriteByte('\n')
		}
		column := 0
		for _, word := range strings.Fields(line) {
			n := len([]rune(word))
			switch {
			case column == 0:
			case column+1+n > width:
				out.WriteByte('\n')
				column = 0
			default:
				out.WriteByte(' ')
				column++
			}
			out.WriteString(word)
			column += n
		}
	}
	return out.String()
}
