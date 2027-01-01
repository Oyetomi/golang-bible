package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Rule is one plain-English check row displayed with ✓ or ✗.
type Rule struct {
	Name    string
	Test    string // the Go test behind it, without subtests; empty in a lab
	OK      bool
	Elapsed float64
	Details []string
}

// CheckResult is the outcome of one test or lab run.
type CheckResult struct {
	Rules    []Rule
	Build    []string
	ExtraLog []string // notable runtime output lines
	Panicked bool
	TimedOut bool // the program was stopped because it ran too long
	Raced    bool
	Took     time.Duration
}

func (r *CheckResult) held() int {
	n := 0
	for _, rule := range r.Rules {
		if rule.OK {
			n++
		}
	}
	return n
}

func (r *CheckResult) passed() bool {
	return len(r.Build) == 0 && !r.Raced && len(r.Rules) > 0 && r.held() == len(r.Rules)
}

type testJSONEvent struct {
	Action     string  `json:"Action"`
	Package    string  `json:"Package"`
	Test       string  `json:"Test"`
	Output     string  `json:"Output"`
	ImportPath string  `json:"ImportPath"`
	Elapsed    float64 `json:"Elapsed"`
}

type testState struct {
	pkg     string
	name    string
	group   string
	parent  bool
	status  string
	elapsed float64
	output  []string
	printed bool
}

// runExerciseTests executes `go test -json` for native exercises/ tracks and streams
// live ✓ / ✗ rows via onRule as each leaf test finishes.
func runExerciseTests(
	ctx context.Context,
	modDir string,
	target string,
	race bool,
	fresh bool, // run every package again, even one whose code didn't change
	onRule func(Rule),
	limit ...time.Duration, // how long a program may run, when 90 seconds is too long
) (*CheckResult, error) {
	timeout := 90 * time.Second
	if len(limit) > 0 && limit[0] > 0 {
		timeout = limit[0]
	}
	args := []string{"test", "-json", "-timeout=" + timeout.String()}
	if fresh {
		args = append(args, "-count=1")
	}
	if race {
		args = append(args, "-race")
	}
	args = append(args, target)

	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = modDir
	cmd.Env = append(os.Environ(), "GOWORK=off")

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	started := time.Now()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("could not start go test: %w (run `dojo doctor`)", err)
	}

	realDir, err := filepath.EvalSymlinks(modDir)
	if err != nil {
		realDir = modDir
	}

	res := &CheckResult{}
	byKey := map[string]*testState{}
	byPkg := map[string][]*testState{}
	failedByPkg := map[string][]*testState{}
	var pkgOrder []string
	seenPkg := map[string]bool{}

	scanner := bufio.NewScanner(stdoutPipe)
	scanner.Buffer(nil, 4<<20)
	for scanner.Scan() {
		var ev testJSONEvent
		if json.Unmarshal(scanner.Bytes(), &ev) != nil {
			continue
		}
		if strings.Contains(ev.Output, "panic: test timed out after") {
			res.TimedOut = true
		}
		if ev.Action == "build-output" {
			text := strings.TrimRight(ev.Output, "\n")
			if text != "" && !strings.HasPrefix(text, "#") {
				res.Build = append(res.Build, text)
			}
			continue
		}
		if ev.Package == "" {
			continue
		}
		if !seenPkg[ev.Package] {
			seenPkg[ev.Package] = true
			pkgOrder = append(pkgOrder, ev.Package)
		}
		if ev.Test == "" {
			if ev.Action == "output" && strings.Contains(ev.Output, "WARNING: DATA RACE") {
				res.Raced = true
			}
			continue
		}
		key := ev.Package + "\x00" + ev.Test
		ts := byKey[key]
		if ts == nil {
			ts = &testState{pkg: ev.Package, name: ev.Test}
			byKey[key] = ts
			byPkg[ev.Package] = append(byPkg[ev.Package], ts)
			for i := strings.LastIndex(ev.Test, "/"); i > 0; i = strings.LastIndex(ev.Test[:i], "/") {
				if parent := byKey[ev.Package+"\x00"+ev.Test[:i]]; parent != nil {
					parent.parent = true
					ts.group = parent.name
					break
				}
			}
		}
		switch ev.Action {
		case "output":
			line := strings.TrimRight(ev.Output, "\n")
			if strings.Contains(line, "WARNING: DATA RACE") {
				res.Raced = true
			}
			ts.output = append(ts.output, line)
		case "pass", "fail", "skip":
			ts.status = ev.Action
			ts.elapsed = ev.Elapsed
			if ev.Action == "fail" {
				failedByPkg[ev.Package] = append(failedByPkg[ev.Package], ts)
			}
			// Stream passing leaf rules immediately for snappy real-time feedback!
			if ev.Action == "pass" && !ts.parent && onRule != nil {
				rule := Rule{
					Name:    humanTestName(ts.name, ts.group),
					Test:    topTest(ts.name),
					OK:      true,
					Elapsed: ts.elapsed,
				}
				ts.printed = true
				res.Rules = append(res.Rules, rule)
				onRule(rule)
			}
		}
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	res.Took = time.Since(started)

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if scanErr != nil {
		return nil, scanErr
	}
	if exitErr := (*exec.ExitError)(nil); waitErr != nil && !errors.As(waitErr, &exitErr) {
		return nil, fmt.Errorf("go test failed: %w", waitErr)
	}
	if len(pkgOrder) == 0 && len(res.Build) == 0 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = "no tests ran (check go.mod / network / dependencies)"
		}
		return nil, fmt.Errorf("go test did not run:\n%s", msg)
	}

	// Reconcile any failing tests (including moving panics back into their failing subtest).
	for _, pkg := range pkgOrder {
		attributePanics(failedByPkg[pkg])
		for _, ts := range byPkg[pkg] {
			if ts.printed || ts.status == "skip" {
				continue
			}
			details, panicked := formatFailureDetails(ts.output, realDir)
			res.Panicked = res.Panicked || panicked
			ok := ts.status == "pass"
			if ts.parent && (ok || len(details) == 0) {
				continue
			}
			if !ok && len(details) == 0 {
				details = []string{"test failed before completing"}
			}
			rule := Rule{
				Name:    humanTestName(ts.name, ts.group),
				Test:    topTest(ts.name),
				OK:      ok,
				Elapsed: ts.elapsed,
				Details: details,
			}
			res.Rules = append(res.Rules, rule)
			if onRule != nil {
				onRule(rule)
			}
		}
	}
	return res, nil
}

// labLimit is how long the program of a lab may run. The slowest needs a few seconds.
var labLimit = 30 * time.Second

// runLabProgram builds a chapter <Lab> directory, runs it, and parses its
// PASS/FAIL lines and the expected last line into the same Rule checklist.
//
// It doesn't use `go run`. Stopping that would leave the program itself running,
// and dojo would wait for it forever.
func runLabProgram(
	ctx context.Context,
	labDir string,
	expect string,
	race bool,
	onRule func(Rule),
) (*CheckResult, error) {
	binDir, err := os.MkdirTemp("", "dojo-lab-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(binDir)
	bin := filepath.Join(binDir, "lab.exe") // the name that works on every system

	args := []string{"build", "-o", bin}
	if race {
		args = append(args, "-race")
	}
	started := time.Now()
	build := exec.CommandContext(ctx, "go", append(args, ".")...)
	build.Dir = labDir
	build.Env = append(os.Environ(), "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		res := &CheckResult{Took: time.Since(started)}
		for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
			if !strings.HasPrefix(line, "#") && strings.TrimSpace(line) != "" {
				res.Build = append(res.Build, line)
			}
		}
		if len(res.Build) == 0 {
			return nil, fmt.Errorf("could not build the lab: %w", err)
		}
		return res, nil
	}

	runCtx, cancel := context.WithTimeout(ctx, labLimit)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin)
	cmd.Dir = labDir
	cmd.WaitDelay = 2 * time.Second // for programs that the lab itself started
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	took := time.Since(started)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	stuck := runCtx.Err() != nil

	res := &CheckResult{Took: took}
	outText := stdout.String()
	errText := stderr.String()

	if strings.Contains(errText, "WARNING: DATA RACE") || strings.Contains(outText, "WARNING: DATA RACE") {
		res.Raced = true
	}
	if strings.Contains(errText, "panic: ") || strings.Contains(errText, "fatal error:") || strings.Contains(errText, "runtime error:") {
		res.Panicked = true
	}

	// Parse self-check lines from stdout into clean checklist rules.
	expectMatched := expect != "" && strings.Contains(outText, expect)
	for _, raw := range strings.Split(strings.TrimRight(outText, "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if expect != "" && line == expect {
			continue
		}
		switch {
		case strings.HasPrefix(line, "PASS ") || strings.HasPrefix(line, "PASS:") || strings.HasPrefix(line, "✓ ") || strings.HasPrefix(line, "OK "):
			label := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(line, "PASS "), "PASS:"), "✓ "), "OK "))
			rule := Rule{Name: label, OK: true}
			res.Rules = append(res.Rules, rule)
			if onRule != nil {
				onRule(rule)
			}
		case strings.HasPrefix(line, "FAIL ") || strings.HasPrefix(line, "FAIL:") || strings.HasPrefix(line, "✗ ") || strings.HasPrefix(line, "ERROR "):
			label := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(line, "FAIL "), "FAIL:"), "✗ "), "ERROR "))
			rule := Rule{Name: label, OK: false}
			res.Rules = append(res.Rules, rule)
			if onRule != nil {
				onRule(rule)
			}
		default:
			res.ExtraLog = append(res.ExtraLog, line)
		}
	}

	if stuck {
		rule := Rule{Name: "The program comes to an end", OK: false, Details: []string{
			fmt.Sprintf("it was still running after %s, so something in it waits forever", labLimit),
			"look for a channel that nobody sends to or closes, a lock that stays locked, or a WaitGroup that never gets to zero",
		}}
		res.Rules = append(res.Rules, rule)
		if onRule != nil {
			onRule(rule)
		}
	}

	if res.Raced {
		rule := Rule{Name: "No data races detected under -race", OK: false, Details: trimRaceSnippet(errText)}
		res.Rules = append(res.Rules, rule)
		if onRule != nil {
			onRule(rule)
		}
	}

	// Always include the overall self-check rule if no individual PASS/FAIL lines were emitted,
	// or if the program exited non-zero / missed expect.
	if len(res.Rules) == 0 || (err != nil && res.passed()) || (!expectMatched && res.passed()) {
		ok := err == nil && expectMatched && !res.Raced
		var details []string
		if !ok {
			if err != nil && strings.TrimSpace(errText) != "" && !res.Raced {
				details = append(details, firstLines(errText, 8)...)
			}
			if !expectMatched {
				details = append(details, fmt.Sprintf("expected output to contain %q", expect))
			}
		}
		rule := Rule{
			Name:    fmt.Sprintf("Self-check prints %q", expect),
			OK:      ok,
			Details: details,
		}
		res.Rules = append(res.Rules, rule)
		if onRule != nil {
			onRule(rule)
		}
	}

	return res, nil
}

func trimRaceSnippet(stderr string) []string {
	var out []string
	for _, line := range strings.Split(stderr, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "====") {
			continue
		}
		out = append(out, t)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func firstLines(s string, limit int) []string {
	var out []string
	for _, line := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		out = append(out, line)
		if len(out) >= limit {
			break
		}
	}
	return out
}

var camelWordRe = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// humanTestName turns Go's TestFoo/a_refund_has_minus into a clean plain sentence.
func humanTestName(full, parent string) string {
	name := full
	if parent != "" && strings.HasPrefix(full, parent+"/") {
		name = strings.TrimPrefix(full, parent+"/")
	} else {
		name = strings.TrimPrefix(name, "Test")
		name = camelWordRe.ReplaceAllString(name, "$1 $2")
	}
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.TrimSpace(name)
	if name == "" {
		return full
	}
	return name
}

func attributePanics(failed []*testState) {
	for i, parent := range failed {
		at := slices.IndexFunc(parent.output, func(l string) bool { return strings.HasPrefix(l, "panic: ") })
		if !parent.parent || at < 0 {
			continue
		}
		block := strings.Join(parent.output[at:], "\n")
		for _, child := range failed[:i] {
			if child.group == parent.name && strings.Contains(block, child.name) {
				child.output = append(child.output, parent.output[at:]...)
				parent.output = parent.output[:at]
				break
			}
		}
	}
}

func formatFailureDetails(lines []string, realDir string) ([]string, bool) {
	var out []string
	panicked := false
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" ||
			strings.HasPrefix(line, "=== RUN") ||
			strings.HasPrefix(line, "=== PAUSE") ||
			strings.HasPrefix(line, "=== CONT") ||
			strings.HasPrefix(line, "--- FAIL:") ||
			strings.HasPrefix(line, "--- PASS:") ||
			strings.HasPrefix(line, "FAIL") {
			continue
		}
		if strings.HasPrefix(line, "panic: ") {
			panicked = true
		}
		if realDir != "" {
			line = strings.ReplaceAll(line, realDir+string(filepath.Separator), "")
		}
		out = append(out, line)
		if len(out) >= 200 {
			break
		}
	}
	return out, panicked
}

func topTest(name string) string {
	top, _, _ := strings.Cut(name, "/")
	return top
}

var testFuncRe = regexp.MustCompile(`(?m)^func (Test\w+)\(`)

// ownTests names the tests that a step brings along. The step's project also
// runs the tests of every step before it.
func ownTests(e *Exercise) (map[string]bool, error) {
	own := map[string]bool{}
	if e.Track.Kind != kindProject {
		return own, nil
	}
	names, err := listFiles(e.testsDir())
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(e.testsDir(), name))
		if err != nil {
			return nil, err
		}
		for _, m := range testFuncRe.FindAllSubmatch(data, -1) {
			own[string(m[1])] = true
		}
	}
	return own, nil
}

var testLineRe = regexp.MustCompile(`^\S+_test\.go:\d+: `)

// firstCase keeps the first failing case of a rule and counts the others. It
// also drops the name of the test file, which says nothing about the rule.
func firstCase(details []string) (first []string, more int) {
	for _, line := range details {
		at := testLineRe.FindString(line)
		if at != "" && len(first) > 0 {
			more++
			continue
		}
		if more == 0 {
			first = append(first, strings.TrimPrefix(line, at))
		}
	}
	const most = 6
	if len(first) > most {
		more += 1
		first = first[:most]
	}
	return first, more
}
