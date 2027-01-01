package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadFullCatalogAndParseAllLabs(t *testing.T) {
	cat, err := loadCatalog(sourceBook())
	if err != nil {
		t.Fatalf("loadCatalog failed: %v", err)
	}

	disputes := cat.track("disputes")
	if want := countExercises(t, "disputes"); disputes == nil || len(disputes.Exercises) != want {
		t.Fatalf("expected disputes track with %d exercises, got %v", want, disputes)
	}

	core := cat.track("interview-core")
	if core == nil || len(core.Exercises) != 18 {
		t.Fatalf("expected interview-core track with 18 exercises, got %v", core)
	}

	nativeCount := 0
	labSectionCount := 0
	fset := token.NewFileSet()
	for _, tr := range cat.Tracks {
		if tr.ID == "interview-core" {
			continue
		}
		if tr.Kind == kindLab {
			labSectionCount += len(tr.Exercises)
			for _, ex := range tr.Exercises {
				if _, err := parser.ParseFile(fset, ex.ID()+"/main.go", ex.LabStarter, 0); err != nil {
					t.Errorf("Lab starter failed go/parser for %s (%s): %v", ex.ID(), ex.LabSourceMDX, err)
				}
				if !ex.hasReference() {
					t.Errorf("Lab %s (%s) missing embedded reference solution", ex.ID(), ex.LabRel)
				} else if _, err := parser.ParseFile(fset, ex.ID()+"/reference.go", ex.LabReference, 0); err != nil {
					t.Errorf("Lab reference failed go/parser for %s (%s): %v", ex.ID(), ex.LabRel, err)
				}
			}
		} else {
			nativeCount += len(tr.Exercises)
			for _, ex := range tr.Exercises {
				if !ex.hasReference() {
					t.Errorf("Native exercise %s missing reference/", ex.ID())
				}
			}
		}
	}

	for _, ex := range core.Exercises {
		if !ex.hasReference() {
			t.Errorf("Interview-core lab %s missing embedded reference solution", ex.ID())
		}
	}

	if want := countExercises(t, "*"); nativeCount != want {
		t.Errorf("expected %d native exercises, got %d", want, nativeCount)
	}
	if want := countChapters(t); labSectionCount != want {
		t.Errorf("expected a lab for each of the %d chapters, got %d", want, labSectionCount)
	}
	t.Logf("Verified catalog: %d native exercises + %d chapter labs (+ %d interview-core)", nativeCount, labSectionCount, len(core.Exercises))
}

func TestDisputesLifecycleAndCatchUp(t *testing.T) {
	cat, err := loadCatalog(sourceBook())
	if err != nil {
		t.Fatalf("loadCatalog: %v", err)
	}
	work := Workspace{Root: t.TempDir()}
	st, err := work.loadState()
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	var out bytes.Buffer
	app := &App{
		catalog: cat,
		work:    work,
		state:   st,
		inBuf:   bufio.NewReader(strings.NewReader("")),
		out:     &out,
		p:       palette{color: false},
	}

	// 1. Jumping to step 3 without --catch-up must refuse clearly.
	step3, err := cat.find("disputes/01-3-over-http", st)
	if err != nil {
		t.Fatalf("find step3: %v", err)
	}
	if err := app.openExercise(step3, false); err == nil || !strings.Contains(err.Error(), "--catch-up") {
		t.Fatalf("expected --catch-up error when skipping ahead, got %v", err)
	}

	// 2. Open step 1 and verify FileStat + starter fails cleanly.
	step1, err := cat.find("disputes/01-1-open-a-dispute", st)
	if err != nil {
		t.Fatalf("find step1: %v", err)
	}
	if err := app.openExercise(step1, false); err != nil {
		t.Fatalf("open step1: %v", err)
	}
	if !strings.Contains(out.String(), "Exercise ready.") {
		t.Fatalf("expected Exercise ready output, got:\n%s", out.String())
	}

	passed, err := app.runCheck(context.Background(), step1, false)
	if err != nil {
		t.Fatalf("runCheck starter: %v", err)
	}
	if passed {
		t.Fatalf("expected starter for %s to fail, but it passed", step1.ID())
	}

	// 3. Sync reference solution and verify tests pass cleanly.
	out.Reset()
	if err := app.syncSolution(step1); err != nil {
		t.Fatalf("syncSolution: %v", err)
	}
	passed, err = app.runCheck(context.Background(), step1, false)
	if err != nil {
		t.Fatalf("runCheck reference: %v", err)
	}
	if !passed {
		t.Fatalf("expected reference for %s to pass:\n%s", step1.ID(), out.String())
	}

	// 4. Reset restores starter and clears Filled marker.
	if err := app.resetExercise(step1); err != nil {
		t.Fatalf("resetExercise: %v", err)
	}
	if app.state.Filled[step1.ID()] {
		t.Fatalf("expected Filled to be cleared after reset")
	}

	// 5. --catch-up to step 3 prepares cleanly.
	if err := app.openExercise(step3, true); err != nil {
		t.Fatalf("open step3 with catchUp: %v", err)
	}
	if !exists(filepath.Join(work.dir(step3), "internal/disputes/httpapi/api.go")) {
		t.Fatalf("expected step3 editable file to exist after catch-up")
	}
}

func TestInterviewCoreLabRunAndFix(t *testing.T) {
	cat, err := loadCatalog(sourceBook())
	if err != nil {
		t.Fatalf("loadCatalog: %v", err)
	}
	work := Workspace{Root: t.TempDir()}
	st, err := work.loadState()
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	var out bytes.Buffer
	app := &App{
		catalog: cat,
		work:    work,
		state:   st,
		inBuf:   bufio.NewReader(strings.NewReader("")),
		out:     &out,
		p:       palette{color: false},
	}

	ex, err := cat.find("interview-core/06-testing", st)
	if err != nil {
		t.Fatalf("find interview-core/06-testing: %v", err)
	}
	if err := app.openExercise(ex, false); err != nil {
		t.Fatalf("openExercise: %v", err)
	}

	// Starter must fail (negative amount + race).
	passed, err := app.runCheck(context.Background(), ex, false)
	if err != nil {
		t.Fatalf("runCheck lab starter: %v", err)
	}
	if passed {
		t.Fatalf("expected lab starter to fail")
	}

	// Fix both bugs in main.go and re-run under -race -> must pass and capture flag!
	mainPath := filepath.Join(work.dir(ex), "main.go")
	raw, err := os.ReadFile(mainPath)
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	fixed := string(raw)
	fixed = strings.Replace(fixed,
		"// BUG: missing guard — negative cents must return an error",
		"if cents <= 0 { return TransferRequest{}, errors.New(\"amount must be positive\") }",
		1,
	)
	fixed = strings.Replace(fixed,
		"// mu sync.Mutex  // BUG: commented out",
		"mu sync.Mutex",
		1,
	)
	fixed = strings.Replace(fixed,
		"func (l *SafeLedger) Deposit(id string, cents int64) error {\n",
		"func (l *SafeLedger) Deposit(id string, cents int64) error {\n\tl.mu.Lock()\n\tdefer l.mu.Unlock()\n",
		1,
	)
	fixed = strings.Replace(fixed,
		"func (l *SafeLedger) Balance(id string) int64 {\n",
		"func (l *SafeLedger) Balance(id string) int64 {\n\tl.mu.Lock()\n\tdefer l.mu.Unlock()\n",
		1,
	)
	if err := os.WriteFile(mainPath, []byte(fixed), 0o644); err != nil {
		t.Fatalf("write fixed main.go: %v", err)
	}

	out.Reset()
	passed, err = app.runCheck(context.Background(), ex, false)
	if err != nil {
		t.Fatalf("runCheck lab fixed: %v", err)
	}
	if !passed {
		t.Fatalf("expected fixed lab to pass, output:\n%s", out.String())
	}
	if app.state.Flags[ex.ID()] != "GO{parser_guards_negatives_mutex_guards_deposits}" {
		t.Fatalf("expected captured flag, got %q", app.state.Flags[ex.ID()])
	}
}

func TestDiffStatAndUnifiedDiff(t *testing.T) {
	before := "a\nb\nc\n"
	after := "a\nB\nc\nd\n"
	add, del := computeLineStats(before, after)
	if add != 2 || del != 1 {
		t.Fatalf("computeLineStats = (%d,%d), want (2,1)", add, del)
	}
	stat := formatDiffStat([]FileStat{{Path: "internal/disputes/dispute.go", Added: add, Deleted: del}}, palette{color: false})
	if !strings.Contains(stat, "internal/disputes/dispute.go |   3 ++-") || !strings.Contains(stat, "1 file changed, 2 insertion(s)(+), 1 deletion(s)(-)") {
		t.Fatalf("unexpected diff stat:\n%s", stat)
	}
	diff := unifiedDiff(before, after)
	if len(diff) == 0 {
		t.Fatalf("expected non-empty unifiedDiff")
	}
}

func TestResolveBibleRoot(t *testing.T) {
	t.Setenv("DOJO_BIBLE", "")
	t.Chdir(t.TempDir())
	got, err := resolveBibleRoot()
	if err != nil || got != sourceBook() {
		t.Fatalf("from another folder: resolveBibleRoot() = %q, %v, want %q", got, err, sourceBook())
	}

	other := t.TempDir()
	for _, dir := range []string{"exercises", "content"} {
		if err := os.Mkdir(filepath.Join(other, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("DOJO_BIBLE", other)
	if got, err := resolveBibleRoot(); err != nil || got != other {
		t.Fatalf("with DOJO_BIBLE: resolveBibleRoot() = %q, %v, want %q", got, err, other)
	}
}

// countExercises counts what is in exercises/, so a new exercise needs no change here.
func countExercises(t *testing.T, track string) int {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(sourceBook(), "exercises", track, "*", "exercise.json"))
	if err != nil || len(found) == 0 {
		t.Fatalf("no exercises for %q: %v", track, err)
	}
	return len(found)
}

func countChapters(t *testing.T) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(sourceBook(), "content", "_manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var chapters []struct{ Path string }
	if err := json.Unmarshal(data, &chapters); err != nil {
		t.Fatal(err)
	}
	return len(chapters)
}

func TestAppendix46StarterDiffAndSyncReference(t *testing.T) {
	cat, err := loadCatalog(sourceBook())
	if err != nil {
		t.Fatalf("loadCatalog: %v", err)
	}
	work := Workspace{Root: t.TempDir()}
	st, err := work.loadState()
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	var out bytes.Buffer
	app := &App{
		catalog: cat,
		work:    work,
		state:   st,
		inBuf:   bufio.NewReader(strings.NewReader("")),
		out:     &out,
		p:       palette{color: false},
	}

	ex, err := cat.find("labs-appendix/46-embedded-ssh-servers-subprocess-pipelines", st)
	if err != nil {
		t.Fatalf("find appendix/46: %v", err)
	}
	if !ex.hasReference() {
		t.Fatalf("expected appendix/46 to have embedded reference solution")
	}
	if err := app.openExercise(ex, false); err != nil {
		t.Fatalf("openExercise: %v", err)
	}
	passed, err := app.runCheck(context.Background(), ex, false)
	if err != nil {
		t.Fatalf("runCheck starter: %v", err)
	}
	if passed {
		t.Fatalf("expected appendix/46 broken starter to fail")
	}

	out.Reset()
	if err := app.showDiff(ex); err != nil {
		t.Fatalf("showDiff: %v", err)
	}
	if !strings.Contains(out.String(), "main.go   - yours   + reference") {
		t.Fatalf("expected lab reference diff header, got:\n%s", out.String())
	}

	out.Reset()
	if err := app.syncSolution(ex); err != nil {
		t.Fatalf("syncSolution: %v", err)
	}
	passed, err = app.runCheck(context.Background(), ex, false)
	if err != nil {
		t.Fatalf("runCheck reference: %v", err)
	}
	if !passed {
		t.Fatalf("expected appendix/46 synced reference to pass, got:\n%s", out.String())
	}
}

func TestGuidedPathAutoProgression(t *testing.T) {
	cat, err := loadCatalog(sourceBook())
	if err != nil {
		t.Fatalf("loadCatalog: %v", err)
	}
	st := &State{Done: map[string]time.Time{}, Filled: map[string]bool{}, Hints: map[string]int{}, Flags: map[string]string{}}

	first := cat.nextGuidedOpen(st)
	if first == nil || first.ID() != "basics/01-welcome" {
		t.Fatalf("expected guided path to start at basics/01-welcome, got %v", first)
	}
	// Counted here, because every new chapter of the book brings more exercises.
	want := 0
	for _, s := range guidedPath {
		for _, id := range s.Tracks {
			if track := cat.track(id); track != nil {
				want += len(track.Exercises)
			}
		}
	}
	stage, pos, total, ok := cat.guidedPosition(first)
	if !ok || pos != 1 || total != want || total < 168 || !strings.Contains(stage.Name, "Stage 1") {
		t.Fatalf("unexpected guidedPosition: stage=%q pos=%d total=%d, want 1 of %d, ok=%v", stage.Name, pos, total, want, ok)
	}

	// Finishing the last exercise of basics must auto-advance to collections/01.
	basics := cat.track("basics")
	lastBasics := basics.Exercises[len(basics.Exercises)-1]
	nextEx, switched := cat.nextAuto(lastBasics, st)
	if !switched || nextEx == nil || nextEx.Track.ID != "collections" || nextEx.Index != 0 {
		t.Fatalf("expected basics end to auto-advance into collections[0], got next=%v switched=%v", nextEx, switched)
	}

	// Finishing the last exercise of together must auto-advance to disk-usage[0].
	together := cat.track("together")
	lastTogether := together.Exercises[len(together.Exercises)-1]
	nextEx, switched = cat.nextAuto(lastTogether, st)
	if !switched || nextEx == nil || nextEx.Track.ID != "disk-usage" || nextEx.Index != 0 {
		t.Fatalf("expected together end to auto-advance into disk-usage[0], got next=%v switched=%v", nextEx, switched)
	}
}
