package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func testApp(t *testing.T, id string) (*App, *Exercise, *bytes.Buffer) {
	t.Helper()
	cat, err := loadCatalog(sourceBook())
	if err != nil {
		t.Fatal(err)
	}
	work := Workspace{Root: t.TempDir()}
	st, err := work.loadState()
	if err != nil {
		t.Fatal(err)
	}
	ex, err := cat.find(id, st)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	return &App{catalog: cat, work: work, state: st, inBuf: bufio.NewReader(strings.NewReader("")), out: &out}, ex, &out
}

func TestPairStartsTheAssistantWithRules(t *testing.T) {
	app, ex, _ := testApp(t, "basics/01-welcome")
	if err := app.openExercise(ex, false); err != nil {
		t.Fatal(err)
	}
	got := filepath.Join(t.TempDir(), "got.txt")
	t.Setenv("GOT", got)
	script := filepath.Join(t.TempDir(), "assistant.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n{ pwd; echo \"$DOJO_PAIR\"; echo \"$1|$2\"; } > \"$GOT\"\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOJO_AGENT", script+" --ask")

	solved, err := app.pair(context.Background(), ex, "")
	if err != nil || solved {
		t.Fatalf("pair() = %v, %v; an assistant that ends with an error is no error of dojo, and it solved nothing", solved, err)
	}
	data, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if !strings.HasSuffix(lines[0], "/basics") || lines[1] != "1" || lines[2] != "--ask|"+pairMessage {
		t.Fatalf("the assistant started with %q", lines)
	}

	brief, err := os.ReadFile(filepath.Join(app.work.moduleDir(ex), "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{ex.Task, ex.Hints[0], ex.Explain, "`01-welcome/welcome.go`", "part-1/01-go-fundamentals.mdx", "What you never do"} {
		if !strings.Contains(string(brief), want) {
			t.Errorf("AGENTS.md doesn't say %q", want)
		}
	}
}

func TestPairBriefFollowsTheExercise(t *testing.T) {
	app, ex, out := testApp(t, "basics/01-welcome")
	if err := app.openExercise(ex, false); err != nil {
		t.Fatal(err)
	}
	if _, err := app.pair(context.Background(), ex, "--files"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), pairMessage) {
		t.Error("the reader isn't told what to send")
	}
	next := app.catalog.next(ex)
	if err := app.openExercise(next, false); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(app.work.moduleDir(next), "AGENTS.md")
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "# The exercise: "+next.Title) {
		t.Error("AGENTS.md is still about the exercise before")
	}

	if err := os.WriteFile(path, []byte("# mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.writePairFiles(next); err == nil {
		t.Error("dojo would write over a file of the reader")
	}
	if data, _ := os.ReadFile(path); string(data) != "# mine\n" {
		t.Error("the reader's file changed")
	}
}

func TestEveryExerciseHasAPairBrief(t *testing.T) {
	app, _, _ := testApp(t, "basics/01-welcome")
	for _, ex := range app.catalog.all() {
		if app.lessonFile(ex) == "" {
			t.Errorf("%s: no chapter found for %q", ex.ID(), ex.Lesson)
		}
		if brief := app.pairBrief(ex); !strings.Contains(brief, ex.Task) || len(ex.Edit) == 0 {
			t.Errorf("%s: the brief has no task or no file", ex.ID())
		}
	}
}

func TestThePairCannotTakeTheSolution(t *testing.T) {
	app, ex, _ := testApp(t, "basics/01-welcome")
	if err := app.openExercise(ex, false); err != nil {
		t.Fatal(err)
	}
	t.Setenv(pairEnv, "1")
	for _, cmd := range []string{"solution", "diff", "next", "reset"} {
		if err := app.dispatch(context.Background(), cmd, nil); err == nil {
			t.Errorf("the pair could run `dojo %s`", cmd)
		}
	}
	if err := app.dispatch(context.Background(), "run", nil); !errors.Is(err, errNotPassing) {
		t.Errorf("the pair has to be able to run the checks, got %v", err)
	}
}

func TestALabThatWaitsForeverIsStopped(t *testing.T) {
	old := labLimit
	labLimit = 300 * time.Millisecond
	t.Cleanup(func() { labLimit = old })
	dir := t.TempDir()
	// The child keeps the output open after the program itself was stopped.
	program := `package main

import (
	"fmt"
	"os"
	"os/exec"
	"time"
)

func main() {
	fmt.Println("PASS first rule")
	c := exec.Command("sleep", "20")
	c.Stdout = os.Stdout
	_ = c.Start()
	time.Sleep(time.Hour)
}
`
	for name, body := range map[string]string{"go.mod": "module lab\n\ngo 1.27\n", "main.go": program} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	started := time.Now()
	res, err := runLabProgram(context.Background(), dir, "ALL CHECKS PASS", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(started); took > 15*time.Second {
		t.Errorf("it took %s to give up", took)
	}
	if res.passed() || !slices.ContainsFunc(res.Rules, func(r Rule) bool { return !r.OK && r.Name == "The program comes to an end" }) {
		t.Errorf("the rules are %+v", res.Rules)
	}
}

func TestFirstCase(t *testing.T) {
	first, more := firstCase([]string{"a_test.go:7: got 1", "want 2", "a_test.go:9: got 3", "want 4", "a_test.go:9: got 5"})
	if strings.Join(first, "|") != "got 1|want 2" || more != 2 {
		t.Errorf("firstCase = %q, %d more", first, more)
	}
}
