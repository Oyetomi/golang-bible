package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A Rule is one acceptance test, named as a plain sentence.
type Rule struct {
	Name    string
	OK      bool
	Details []string
}

// A Report is what `go test` said about one package.
type Report struct {
	Rules    []Rule
	Build    []string // compiler messages; the tests did not run
	Panicked bool
}

func (r *Report) held() (n int) {
	for _, rule := range r.Rules {
		if rule.OK {
			n++
		}
	}
	return n
}

func (r *Report) passed() bool {
	return len(r.Build) == 0 && len(r.Rules) > 0 && r.held() == len(r.Rules)
}

// merge joins the packages of a project into one checklist.
func merge(reports map[string]*Report, order []string) *Report {
	all := &Report{}
	for _, pkg := range order {
		r := reports[pkg]
		all.Rules = append(all.Rules, r.Rules...)
		all.Build = append(all.Build, r.Build...)
		all.Panicked = all.Panicked || r.Panicked
	}
	return all
}

// goTest runs the tests in dir and groups the results by package.
func goTest(ctx context.Context, dir string, args ...string) (map[string]*Report, []string, error) {
	cmd := exec.CommandContext(ctx, "go", append([]string{"test", "-json", "-count=1"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		return nil, nil, fmt.Errorf("could not run go test: %w (try `doctor`)", err)
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	// Stack traces use the real path, so compare against that, not a symlink.
	realDir, linkErr := filepath.EvalSymlinks(dir)
	if linkErr != nil {
		return nil, nil, linkErr
	}
	reports, order, parseErr := parse(&stdout, realDir)
	if parseErr != nil {
		return nil, nil, parseErr
	}
	if len(order) == 0 {
		// go could not even start: a broken go.mod, a missing download.
		return nil, nil, fmt.Errorf("go test did not run:\n%s", strings.TrimSpace(stderr.String()))
	}
	return reports, order, nil
}

type event struct {
	Action, Package, Test, Output, ImportPath string
}

type testRun struct {
	name   string
	group  string // the test it is a subtest of, or ""
	status string
	parent bool // has subtests
	output []string
}

func parse(r io.Reader, dir string) (map[string]*Report, []string, error) {
	reports := map[string]*Report{}
	tests := map[string][]*testRun{}
	failed := map[string][]*testRun{} // in the order they ended
	byName := map[string]*testRun{}
	var order []string
	report := func(pkg string) *Report {
		if reports[pkg] == nil {
			reports[pkg] = &Report{}
			order = append(order, pkg)
		}
		return reports[pkg]
	}

	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 4<<20)
	for lines.Scan() {
		var ev event
		if json.Unmarshal(lines.Bytes(), &ev) != nil {
			continue // go prints a few plain lines among the events
		}
		if ev.Action == "build-output" {
			pkg, _, _ := strings.Cut(ev.ImportPath, " ") // "shop [shop.test]"
			if text := strings.TrimRight(ev.Output, "\n"); !strings.HasPrefix(text, "#") {
				rep := report(strings.TrimSuffix(pkg, "_test"))
				rep.Build = append(rep.Build, text)
			}
			continue
		}
		if ev.Package == "" {
			continue
		}
		report(ev.Package)
		if ev.Test == "" {
			continue
		}
		key := ev.Package + "\x00" + ev.Test
		t := byName[key]
		if t == nil {
			t = &testRun{name: ev.Test}
			byName[key] = t
			tests[ev.Package] = append(tests[ev.Package], t)
			// The name of a rule can contain a slash too, as in "GET /shifts works",
			// so look for the longest part that is a test.
			for i := strings.LastIndex(ev.Test, "/"); i > 0; i = strings.LastIndex(ev.Test[:i], "/") {
				if p := byName[ev.Package+"\x00"+ev.Test[:i]]; p != nil {
					p.parent = true
					t.group = p.name
					break
				}
			}
		}
		switch ev.Action {
		case "output":
			t.output = append(t.output, strings.TrimRight(ev.Output, "\n"))
		case "pass", "fail", "skip":
			t.status = ev.Action
			if t.status == "fail" {
				failed[ev.Package] = append(failed[ev.Package], t)
			}
		}
	}
	if err := lines.Err(); err != nil {
		return nil, nil, err
	}

	for pkg, runs := range tests {
		rep := reports[pkg]
		returnPanic(failed[pkg])
		for _, t := range runs {
			details, panicked := explain(t.output, dir)
			rep.Panicked = rep.Panicked || panicked
			ok := t.status == "pass"
			// A group of subtests is a heading, unless it failed by itself.
			if t.parent && (ok || len(details) == 0) {
				continue
			}
			if t.status == "skip" {
				continue
			}
			if ok {
				details = nil
			} else if len(details) == 0 {
				details = []string{"the test stopped before it could finish"}
			}
			rep.Rules = append(rep.Rules, Rule{Name: sentence(t.name, t.group), OK: ok, Details: details})
		}
	}
	return reports, order, nil
}

// returnPanic moves a panic to the subtest it happened in. Go closes a subtest
// before it prints the panic, so the text arrives under the parent's name.
func returnPanic(failed []*testRun) {
	for i, parent := range failed {
		at := slices.IndexFunc(parent.output, func(line string) bool { return strings.HasPrefix(line, "panic: ") })
		if !parent.parent || at < 0 {
			continue
		}
		// The stack is that of the goroutine that panicked. It mentions the parent's
		// own function only when the parent itself panicked, not a subtest.
		top, _, _ := strings.Cut(parent.name, "/")
		if slices.ContainsFunc(parent.output[at:], func(line string) bool { return strings.Contains(line, "."+top+"(") }) {
			continue
		}
		for _, child := range slices.Backward(failed[:i]) {
			if strings.HasPrefix(child.name, parent.name+"/") {
				child.output = append(child.output, parent.output[at:]...)
				parent.output = parent.output[:at]
				break
			}
		}
	}
}

var (
	logLine   = regexp.MustCompile(`^\s*(\S+_test\.go:\d+): (.*)$`)
	frameLine = regexp.MustCompile(`^\s+(\S+\.go):(\d+)`)
	wordStart = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

const maxDetails = 12

// explain keeps the lines of a test's output that help the reader: failure
// messages, whatever their program printed, and for a panic the line of their
// own code it came from instead of the whole stack.
func explain(output []string, dir string) (details []string, panicked bool) {
	inRace := false
	for i, line := range output {
		if strings.HasPrefix(line, "WARNING: DATA RACE") {
			inRace = true
			if text := describeRace(output[i+1:]); !slices.Contains(details, text) && len(details) < maxDetails {
				details = append(details, text)
			}
		}
		if inRace {
			inRace = !strings.HasPrefix(line, "=====")
			continue
		}
		if strings.HasPrefix(line, "panic: ") {
			details = append(details, strings.TrimSuffix(line, " [recovered, repanicked]"))
			if at := ownFrame(output[i:], dir); at != "" {
				details = append(details, "at "+at)
			}
			return details, true
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "===") || strings.HasPrefix(trimmed, "--- ") || strings.HasSuffix(trimmed, "race detected during execution of test") {
			continue
		}
		if m := logLine.FindStringSubmatch(line); m != nil {
			trimmed = m[2] + "  (" + m[1] + ")"
		}
		details = append(details, trimmed)
	}
	// A test that logs a lot says what's wrong at the end.
	if first, last := maxDetails/3, len(details)-maxDetails*2/3; len(details) > maxDetails {
		details = slices.Concat(details[:first], []string{"… more output hidden"}, details[last:])
	}
	return details, false
}

var accessLine = regexp.MustCompile(`^(?:Previous )?([Rr]ead|[Ww]rite) at `)

// describeRace turns the race detector's report into one sentence: the line of
// each of the two accesses. The first frame below an access that isn't inside
// Go itself is the one that matters.
func describeRace(report []string) string {
	var places []string
	waiting := ""
	for _, line := range report {
		if strings.HasPrefix(line, "=====") {
			break
		}
		if m := accessLine.FindStringSubmatch(line); m != nil {
			waiting = strings.ToLower(m[1])
			continue
		}
		m := frameLine.FindStringSubmatch(line)
		if waiting == "" || m == nil || strings.HasPrefix(m[1], filepath.Join(build.Default.GOROOT, "src")) {
			continue
		}
		places = append(places, waiting+" at "+filepath.Base(m[1])+":"+m[2])
		waiting = ""
	}
	return "data race: two goroutines used the same variable without taking turns (" + strings.Join(places, ", ") + ")"
}

func ownFrame(stack []string, dir string) string {
	for _, line := range stack {
		m := frameLine.FindStringSubmatch(line)
		if m == nil || strings.HasSuffix(m[1], "_test.go") {
			continue
		}
		if rel, err := filepath.Rel(dir, m[1]); err == nil && filepath.IsLocal(rel) {
			return rel + ":" + m[2]
		}
	}
	return ""
}

// sentence turns "TestTotal/an_empty_cart_costs_nothing" into the words after
// its group, and a test without subtests into spaced words.
func sentence(name, group string) string {
	if group != "" {
		return strings.ReplaceAll(name[len(group)+1:], "_", " ")
	}
	name = strings.TrimPrefix(name, "Test")
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ToLower(wordStart.ReplaceAllString(name, "$1 $2"))
	return name
}
