// Package layer says which tests belong to which layer. The measurements of
// chapter 5 use it, so that they all mean the same.
package layer

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// A Layer is a group of tests that run in the same way.
type Layer struct {
	Name     string
	Packages []string
	Run      string // -run; empty: all tests of the packages
}

// All are the layers, from the fastest to the slowest. "web" is everything that
// tests HTTP and the contract in memory, without a database.
//
// Two packages are missing: pgtest and await only help other tests. So is
// TestYourTest, which tests a test.
var All = []Layer{
	{"rules", []string{"./internal/disputes"}, ""},
	{"web", []string{"./api", "./internal/disputes/httpapi", "./cmd/disputesctl"}, ""},
	{"repository", []string{"./internal/disputes/pgstore", "./internal/disputes/memstore"}, ""},
	{"component", []string{"./cmd/disputesd"}, "^(TestRun|TestDatabase|TestTokenList|TestService|TestLateEvidence)$"},
	{"end-to-end", []string{"./cmd/disputesd"}, "^TestProcess$"},
}

// A Result is what a layer found out.
type Result struct {
	Passed int       // tests without subtests that passed
	Failed []Failure // and those that didn't, in the order in which they ended
}

// A Failure is one test and the first line of what it said.
type Failure struct{ Test, Said string }

// Test runs one layer in the module in dir, with the race detector.
func (l Layer) Test(dir string) (Result, error) {
	args := []string{"test", "-race", "-count=1", "-json"}
	if l.Run != "" {
		args = append(args, "-run", l.Run)
	}
	cmd := exec.Command("go", append(args, l.Packages...)...)
	cmd.Dir = dir
	out, runErr := cmd.Output()

	type event struct{ Action, Package, Test, Output, FailedBuild string }
	said := map[string][]string{}
	parents := map[string]bool{}
	var ended []event
	lines := bufio.NewScanner(bytes.NewReader(out))
	lines.Buffer(nil, 1<<22)
	for lines.Scan() {
		var e event
		if json.Unmarshal(lines.Bytes(), &e) != nil {
			continue
		}
		if e.FailedBuild != "" {
			return Result{}, fmt.Errorf("%s doesn't compile", e.FailedBuild)
		}
		if e.Test == "" {
			continue
		}
		key := e.Package + " " + e.Test
		if i := strings.LastIndex(key, "/"); i > strings.Index(key, " ") {
			parents[key[:i]] = true
		}
		switch text := strings.TrimSpace(e.Output); {
		case e.Action == "output" && text != "" && !strings.HasPrefix(text, "===") && !strings.HasPrefix(text, "---"):
			said[key] = append(said[key], text)
		case e.Action == "pass" || e.Action == "fail":
			ended = append(ended, e)
		}
	}
	var r Result
	for _, e := range ended {
		key := e.Package + " " + e.Test
		if parents[key] && !(e.Action == "fail" && len(said[key]) > 0) {
			continue
		}
		if e.Action == "pass" {
			r.Passed++
			continue
		}
		first := "(it said nothing)"
		if len(said[key]) > 0 {
			first = said[key][0]
		}
		r.Failed = append(r.Failed, Failure{e.Test, first})
	}
	if runErr != nil && len(r.Failed) == 0 {
		return r, fmt.Errorf("go test ended with %w, and no test failed:\n%s", runErr, out)
	}
	return r, nil
}
