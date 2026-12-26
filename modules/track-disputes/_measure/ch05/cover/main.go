// Cover compares three versions of the test for late evidence: how much of the
// program each of them runs, and how many broken services each of them notices.
package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"meridian/measure/internal/plant"
)

// The draft of step 05-4.
//
//go:embed draft.txt
var draft string

// The finished test with the same requests, and without a single check.
//
//go:embed unchecked.txt
var unchecked string

func main() {
	log.SetFlags(0)
	fmt.Printf("%-24s %-22s %s\n", "the test", "runs of our program", "broken services noticed")
	for _, v := range []struct{ name, text string }{{"the draft", draft}, {"finished", ""}, {"finished, no checks", unchecked}} {
		covered, noticed := try(v.text)
		fmt.Printf("%-24s %-22s %d of 5\n", v.name, covered, noticed)
	}
}

var percent = regexp.MustCompile(`coverage: ([0-9.]+%) of statements`)

func try(text string) (covered string, noticed int) {
	dir, err := plant.Fresh()
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if text != "" {
		if err := os.WriteFile(filepath.Join(dir, "cmd/disputesd/late_test.go"), []byte(text), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	run := func(args ...string) string {
		cmd := exec.Command("go", append([]string{"test", "-count=1", "-v"}, append(args, "./cmd/disputesd")...)...)
		cmd.Dir = dir
		out, _ := cmd.CombinedOutput() // a version that lets something through fails
		return string(out)
	}
	out := run("-run=^TestLateEvidence$", "-coverpkg=./internal/disputes,./internal/disputes/httpapi,./internal/disputes/pgstore")
	m := percent.FindStringSubmatch(out)
	if m == nil || !strings.Contains(out, "--- PASS: TestLateEvidence") {
		log.Fatal(out)
	}
	out = run("-run=^TestYourTest$")
	return m[1], strings.Count(out, "--- PASS: TestYourTest/your_test_notices_a_service")
}
