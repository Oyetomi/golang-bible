package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// newApp builds a small practice folder: one track of separate exercises and
// one two-step project. The tests run the real go command on it.
func newApp(t *testing.T, input string) (*App, *strings.Builder) {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"basics/track.json":                    `{"title":"Basics","order":1,"kind":"exercises","about":"Small steps."}`,
		"basics/go.mod":                        "module basics\n\ngo 1.27\n",
		"basics/01-double/exercise.json":       `{"title":"Double it","lesson":"/x","task":"Return twice n.","edit":["double.go"],"hints":["a","b"],"explain":"Why?"}`,
		"basics/01-double/starter/double.go":   "package double\n\nfunc Double(n int) int {\n\treturn n\n}\n",
		"basics/01-double/reference/double.go": "package double\n\nfunc Double(n int) int {\n\treturn n * 2\n}\n",
		"basics/01-double/tests/double_test.go": `package double

import "testing"

func TestDouble(t *testing.T) {
	t.Run("two becomes four", func(t *testing.T) {
		if got := Double(2); got != 4 {
			t.Errorf("Double(2) = %d, want 4", got)
		}
	})
	t.Run("zero stays zero", func(t *testing.T) {
		if got := Double(0); got != 0 {
			t.Errorf("Double(0) = %d, want 0", got)
		}
	})
}
`,
		"basics/02-last/exercise.json":     `{"title":"Last","lesson":"/x","task":"Return the last item.","edit":["last.go"],"hints":["a","b"],"explain":"Why?"}`,
		"basics/02-last/starter/last.go":   "package last\n\nfunc Last(s []int) int {\n\treturn -1\n}\n",
		"basics/02-last/reference/last.go": "package last\n\nfunc Last(s []int) int {\n\treturn s[len(s)-1]\n}\n",
		"basics/02-last/tests/last_test.go": `package last

import "testing"

func TestLastItemIsReturned(t *testing.T) {
	if got := Last([]int{1, 2}); got != 2 {
		t.Errorf("got %d, want 2", got)
	}
}
`,
		"shop/track.json":                    `{"title":"Shop","order":2,"kind":"project","about":"One program."}`,
		"shop/01-price/exercise.json":        `{"title":"Price","lesson":"/x","task":"Price.","edit":["price.go"],"hints":["a","b"],"explain":"Why?"}`,
		"shop/01-price/starter/go.mod":       "module shop\n\ngo 1.27\n",
		"shop/01-price/starter/price.go":     "package shop\n\nfunc Price() int { return 0 }\n",
		"shop/01-price/reference/price.go":   "package shop\n\nfunc Price() int { return 5 }\n",
		"shop/01-price/tests/step01_test.go": "package shop\n\nimport \"testing\"\n\nfunc TestPriceIsFive(t *testing.T) {\n\tif Price() != 5 {\n\t\tt.Error(\"want 5\")\n\t}\n}\n",
		"shop/02-total/exercise.json":        `{"title":"Total","lesson":"/x","task":"Total.","edit":["total.go"],"hints":["a","b"],"explain":"Why?"}`,
		"shop/02-total/starter/total.go":     "package shop\n\nfunc Total(n int) int { return 0 }\n",
		"shop/02-total/reference/total.go":   "package shop\n\nfunc Total(n int) int { return n * Price() }\n",
		"shop/02-total/tests/step02_test.go": "package shop\n\nimport \"testing\"\n\nfunc TestTotalUsesThePrice(t *testing.T) {\n\tif Total(3) != 15 {\n\t\tt.Error(\"want 15\")\n\t}\n}\n",
	}
	for name, text := range files {
		if err := writeFile(filepath.Join(root, "exercises", name), []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	return openApp(t, root, input)
}

func openApp(t *testing.T, root, input string) (*App, *strings.Builder) {
	t.Helper()
	catalog, err := loadCatalog(filepath.Join(root, "exercises"))
	if err != nil {
		t.Fatal(err)
	}
	out := &strings.Builder{}
	a := &App{catalog: catalog, root: root, work: Workspace{Root: filepath.Join(root, "my-work")}, in: bufio.NewReader(strings.NewReader(input)), out: out, asks: input != ""}
	if a.state, err = a.work.load(); err != nil {
		t.Fatal(err)
	}
	return a, out
}

func do(t *testing.T, a *App, command ...string) {
	t.Helper()
	if err := a.command(t.Context(), command[0], command[1:]); err != nil {
		t.Fatalf("%v: %v", command, err)
	}
}

func edit(t *testing.T, a *App, name, text string) {
	t.Helper()
	if err := writeFile(filepath.Join(a.work.Root, name), []byte(text)); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, a *App, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(a.work.Root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func wantText(t *testing.T, out *strings.Builder, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(out.String(), part) {
			t.Errorf("output is missing %q:\n%s", part, out)
		}
	}
}

const (
	rightDouble = "package double\n\nfunc Double(n int) int {\n\treturn n + n\n}\n"
	doubleGo    = "basics/01-double/double.go"
)

func TestRunShowsRulesAndRemembersSuccess(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "")
	do(t, a, "start")
	if err := a.command(t.Context(), "run", nil); err != errNotPassing {
		t.Fatalf("run on the starter = %v, want errNotPassing", err)
	}
	wantText(t, out, "✗ two becomes four", "Double(2) = 2, want 4  (double_test.go:8)", "✓ zero stays zero", "1 of 2 rules hold")

	edit(t, a, doubleGo, rightDouble)
	do(t, a, "run")
	wantText(t, out, "All 2 rules hold.", "Before you move on: Why?")

	again, _ := openApp(t, a.root, "") // a new process
	if !again.state.done(again.catalog.Tracks[0].Exercises[0]) {
		t.Error("a passing run was not saved")
	}
}

func TestCompileErrorIsShownPlainly(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "")
	do(t, a, "start", "double")
	edit(t, a, doubleGo, "package double\n\nfunc Double(n int) int {\n\treturn m\n}\n")
	if err := a.command(t.Context(), "run", nil); err != errNotPassing {
		t.Fatal(err)
	}
	wantText(t, out, "doesn't compile yet", "undefined: m")
}

func TestPanicPointsAtTheReadersLine(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "")
	do(t, a, "start", "last")
	edit(t, a, "basics/02-last/last.go", "package last\n\nfunc Last(s []int) int {\n\treturn s[len(s)]\n}\n")
	if err := a.command(t.Context(), "run", nil); err != errNotPassing {
		t.Fatal(err)
	}
	wantText(t, out, "✗ last item is returned", "index out of range [2] with length 2", "at 02-last/last.go:4")
	if strings.Contains(out.String(), "goroutine ") {
		t.Errorf("the whole stack was printed:\n%s", out)
	}
}

func TestPanicBelongsToTheSubtestThatPanicked(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "")
	do(t, a, "start", "double")
	edit(t, a, doubleGo, "package double\n\nfunc Double(n int) int {\n\tif n == 0 {\n\t\tpanic(\"no zero\")\n\t}\n\treturn n * 2\n}\n")
	if err := a.command(t.Context(), "run", nil); err != errNotPassing {
		t.Fatal(err)
	}
	wantText(t, out, "✓ two becomes four", "✗ zero stays zero\n      panic: no zero\n      at 01-double/double.go:5", "1 of 2 rules hold")
	if strings.Contains(out.String(), "✗ double\n") {
		t.Errorf("the panic was shown as an extra rule:\n%s", out)
	}
}

func TestPanicOutsideASubtestStaysWithItsParent(t *testing.T) {
	t.Parallel()
	events := `{"Action":"run","Package":"p","Test":"TestGroup"}
{"Action":"run","Package":"p","Test":"TestGroup/first"}
{"Action":"output","Package":"p","Test":"TestGroup/first","Output":"    p_test.go:9: got 1, want 2\n"}
{"Action":"fail","Package":"p","Test":"TestGroup/first"}
{"Action":"output","Package":"p","Test":"TestGroup","Output":"panic: between subtests\n"}
{"Action":"output","Package":"p","Test":"TestGroup","Output":"p.TestGroup(0xc000)\n"}
{"Action":"fail","Package":"p","Test":"TestGroup"}
`
	reports, _, err := parse(strings.NewReader(events), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(reports["p"].Rules)
	if want := "[{group false [panic: between subtests]} {first false [got 1, want 2  (p_test.go:9)]}]"; got != want {
		t.Errorf("rules are %s\nwant %s", got, want)
	}
}

func TestDataRaceIsOneSentence(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "")
	e, err := a.catalog.find("double", a.state)
	if err != nil {
		t.Fatal(err)
	}
	e.Race = true
	do(t, a, "start", "double")
	edit(t, a, doubleGo, `package double

func Double(n int) int {
	total := 0
	done := make(chan bool)
	go func() {
		total += n
		done <- true
	}()
	total += n
	<-done
	return total
}
`)
	if err := a.command(t.Context(), "run", nil); err != errNotPassing {
		t.Fatalf("a racy program passed: %v", err)
	}
	wantText(t, out, "data race: two goroutines used the same variable", "at double.go:7", "at double.go:10")
	if strings.Contains(out.String(), "Goroutine ") || strings.Contains(out.String(), "race detected during") {
		t.Errorf("the raw race report was printed:\n%s", out)
	}
}

func TestEditedTestsAreRestoredAndKept(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "")
	do(t, a, "start")
	edit(t, a, "basics/01-double/double_test.go", "package double\n")
	if err := a.command(t.Context(), "run", nil); err != errNotPassing {
		t.Fatalf("an emptied test file must not pass: %v", err)
	}
	wantText(t, out, "double_test.go had been edited")
	saved, _ := filepath.Glob(a.work.meta("backups", "*", "double_test.go"))
	if len(saved) != 1 {
		t.Errorf("found %d backups of the edited test, want 1", len(saved))
	}
}

func TestResetAndSolutionKeepTheReadersCode(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"reset", "solution"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			a, _ := newApp(t, "")
			do(t, a, "start")
			const mine = "package double\n\n// my own attempt\nfunc Double(n int) int { return n }\n"
			edit(t, a, doubleGo, mine)
			do(t, a, command)
			if read(t, a, doubleGo) == mine {
				t.Error("the file was not replaced")
			}
			saved, _ := filepath.Glob(a.work.meta("backups", "*", "double.go"))
			if len(saved) != 1 {
				t.Fatalf("found %d backups, want 1", len(saved))
			}
			if got, _ := os.ReadFile(saved[0]); string(got) != mine {
				t.Errorf("the backup holds %q", got)
			}
		})
	}
}

func TestARenamedFileDoesNotComeBack(t *testing.T) {
	t.Parallel()
	a, _ := newApp(t, "")
	do(t, a, "start")
	if err := os.Remove(filepath.Join(a.work.Root, doubleGo)); err != nil {
		t.Fatal(err)
	}
	edit(t, a, "basics/01-double/twice.go", rightDouble)
	do(t, a, "run")
	do(t, a, "start")
	if exists(filepath.Join(a.work.Root, doubleGo)) {
		t.Error("starting again restored a file the reader had renamed")
	}
}

func TestProjectStepsBuildOnTheReadersCode(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "")
	err := a.command(t.Context(), "start", []string{"total"})
	if err == nil || !strings.Contains(err.Error(), "builds on shop/01-price") {
		t.Fatalf("starting step 2 first = %v", err)
	}
	do(t, a, "start", "shop")
	const mine = "package shop\n\n// mine\nfunc Price() int { return 5 }\n"
	edit(t, a, "shop/price.go", mine)
	do(t, a, "run")
	do(t, a, "next")
	if read(t, a, "shop/price.go") != mine {
		t.Error("the next step replaced the reader's code")
	}
	if err := a.command(t.Context(), "run", nil); err != errNotPassing {
		t.Fatal(err)
	}
	wantText(t, out, "✓ price is five", "✗ total uses the price")
}

func TestCatchUpFillsInEarlierSteps(t *testing.T) {
	t.Parallel()
	a, _ := newApp(t, "")
	do(t, a, "start", "--catch-up", "total")
	if got := read(t, a, "shop/price.go"); !strings.Contains(got, "return 5") {
		t.Errorf("step 1 was not filled in: %q", got)
	}
	edit(t, a, "shop/total.go", "package shop\n\nfunc Total(n int) int { return n * Price() }\n")
	do(t, a, "run")
	steps := a.catalog.Tracks[1].Exercises
	if a.state.done(steps[0]) || !a.state.done(steps[1]) {
		t.Error("only the step the reader wrote should count as finished")
	}
	do(t, a, "start", "total") // the filled step must not block this
}

// addRound adds a third step to the shop. The price is now in cents, so the step
// brings a new price.go, drops the old price test and replaces the total test.
func addRound(t *testing.T, a *App, input string) (*App, *strings.Builder) {
	t.Helper()
	files := map[string]string{
		"exercise.json":        `{"title":"Round","lesson":"/x","task":"Round.","edit":["round.go"],"remove":["step01_test.go"],"hints":["a","b"],"explain":"Why?"}`,
		"given/price.go":       "package shop\n\nfunc Price() int { return 500 }\n",
		"starter/round.go":     "package shop\n\nfunc Round(n int) int { return n }\n",
		"reference/round.go":   "package shop\n\nfunc Round(n int) int { return n / 100 * 100 }\n",
		"tests/step02_test.go": "package shop\n\nimport \"testing\"\n\nfunc TestTotalIsInCents(t *testing.T) {\n\tif Total(3) != 1500 {\n\t\tt.Error(\"want 1500\")\n\t}\n}\n",
		"tests/step03_test.go": "package shop\n\nimport \"testing\"\n\nfunc TestRoundDropsTheCents(t *testing.T) {\n\tif Round(199) != 100 {\n\t\tt.Error(\"want 100\")\n\t}\n}\n",
	}
	for name, text := range files {
		if err := writeFile(filepath.Join(a.root, "exercises", "shop", "03-round", name), []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	return openApp(t, a.root, input)
}

func TestAStepCanReplaceAndRemoveEarlierFiles(t *testing.T) {
	t.Parallel()
	a, _ := newApp(t, "")
	a, out := addRound(t, a, "")
	do(t, a, "start", "shop")
	const mine = "package shop\n\n// mine\nfunc Price() int { return 5 }\n"
	edit(t, a, "shop/price.go", mine)
	do(t, a, "run")
	do(t, a, "next")
	edit(t, a, "shop/total.go", "package shop\n\nfunc Total(n int) int { return n * Price() }\n")
	do(t, a, "run")
	do(t, a, "next")

	wantText(t, out, "Yours were saved in", "Given   "+a.rel(filepath.Join(a.work.Root, "shop", "price.go")))
	if got := read(t, a, "shop/price.go"); !strings.Contains(got, "500") {
		t.Errorf("the given file isn't in place: %q", got)
	}
	saved, err := filepath.Glob(filepath.Join(a.work.Root, ".bible", "backups", "shop-03-round-*", "price.go"))
	if err != nil || len(saved) != 1 {
		t.Fatalf("backups of price.go = %v, %v; want one", saved, err)
	}
	if data, _ := os.ReadFile(saved[0]); string(data) != mine {
		t.Errorf("the backup holds %q", data)
	}

	out.Reset()
	edit(t, a, "shop/round.go", "package shop\n\nfunc Round(n int) int { return n - n%100 }\n")
	do(t, a, "run") // the old price test must not come back, and the new total test counts
	wantText(t, out, "✓ total is in cents", "✓ round drops the cents")
	if strings.Contains(out.String(), "price is five") || strings.Contains(out.String(), "had been edited") {
		t.Errorf("an old test came back, or a new one looked like an edit:\n%s", out)
	}
}

func TestOnlyTheReadersCodeIsWorthABackup(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"internal/store.go":      true,
		"queries.sql":            true,
		"internal/store_test.go": false,
		"go.mod":                 false,
		"go.sum":                 false,
		"tools.mod":              false,
		"tools.sum":              false,
	} {
		if got := isTheirs(name); got != want {
			t.Errorf("isTheirs(%q) = %v; want %v", name, got, want)
		}
	}
}

func TestVerifyChecksOneChapterOfAProject(t *testing.T) {
	t.Parallel()
	a, _ := newApp(t, "")
	a, _ = addRound(t, a, "")
	shop := filepath.Join(a.root, "exercises", "shop")
	for from, to := range map[string]string{"01-price": "01-1-price", "02-total": "01-2-total", "03-round": "02-1-round"} {
		if err := os.Rename(filepath.Join(shop, from), filepath.Join(shop, to)); err != nil {
			t.Fatal(err)
		}
	}
	a, out := openApp(t, a.root, "")
	do(t, a, "verify", "shop/02")
	wantText(t, out, "✓ shop: 1 starters")
	do(t, a, "verify", "shop")
	wantText(t, out, "✓ shop: 3 starters")
	if err := a.command(t.Context(), "verify", []string{"shop/09"}); err == nil {
		t.Error("verify accepted a chapter that doesn't exist")
	}
	do(t, a, "start", "--catch-up", "round") // the short name has neither number
}

func TestSharesCoverEveryPartOnce(t *testing.T) {
	t.Parallel()
	parts := make([]part, 23)
	for i := range parts {
		parts[i] = part{{Slug: fmt.Sprint(i)}}
	}
	for all := 1; all <= 25; all++ {
		seen := map[string]int{}
		for n := 1; n <= all; n++ {
			for _, p := range (share{n, all}).of(parts) {
				seen[p[0].Slug]++
			}
		}
		for _, p := range parts {
			if seen[p[0].Slug] != 1 {
				t.Errorf("with %d shares, part %s is checked %d times, want once", all, p[0].Slug, seen[p[0].Slug])
			}
		}
	}
}

func TestVerifyTakesOnlyItsShare(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "")
	do(t, a, "verify", "-share", "2/2")
	wantText(t, out, "✓ shop: 2 starters")
	if strings.Contains(out.String(), "basics") {
		t.Errorf("the second share also checked the first one's work:\n%s", out)
	}
	for _, wrong := range [][]string{{"-share"}, {"-share", "3"}, {"-share", "0/2"}, {"-share", "3/2"}, {"-share", "1/0"}} {
		if err := a.command(t.Context(), "verify", wrong); err == nil {
			t.Errorf("verify %v was accepted", wrong)
		}
	}
}

func TestTheReferenceDoesNotCountAsFinished(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "")
	do(t, a, "start")
	do(t, a, "solution")
	do(t, a, "run")
	wantText(t, out, "All 2 rules hold.", "doesn't count as finished")
	e := a.catalog.Tracks[0].Exercises[0]
	if a.state.done(e) {
		t.Error("the reference was counted as the reader's work")
	}
	do(t, a, "reset")
	edit(t, a, doubleGo, rightDouble)
	do(t, a, "run")
	if !a.state.done(e) {
		t.Error("the reader's own version was not counted after a reset")
	}
}

func TestPromptChecksAgainHintsAndMovesOn(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "h\nn\n\nq\n")
	do(t, a, "start")
	edit(t, a, doubleGo, rightDouble)
	do(t, a, "run")
	wantText(t, out, "Hint 1 of 2.", "Basics · exercise 2 of 2 · Last", "✗ last item is returned")
	if a.state.Current != "basics/02-last" {
		t.Errorf("current = %s", a.state.Current)
	}
}

func TestVerifyAcceptsGoodExercisesAndNamesBadOnes(t *testing.T) {
	t.Parallel()
	a, out := newApp(t, "")
	do(t, a, "verify")
	wantText(t, out, "✓ basics: 2 starters", "✓ shop: 2 starters")

	dir := filepath.Join(a.root, "exercises")
	breaks := map[string]string{
		"basics/01-double/starter/double.go": rightDouble,                                                 // already passes
		"basics/02-last/reference/last.go":   "package last\n\nfunc Last(s []int) int {\n\treturn 7\n}\n", // wrong reference
		"shop/02-total/starter/price.go":     "package shop\n",                                            // would be skipped
	}
	for name, text := range breaks {
		if err := writeFile(filepath.Join(dir, name), []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	bad, out := openApp(t, a.root, "")
	if err := bad.command(t.Context(), "verify", nil); err == nil {
		t.Fatal("verify accepted broken exercises")
	}
	wantText(t, out, "basics/01-double: starter already passes", "basics/02-last: reference fails", "price.go already exists in 01-price")
}

func TestSavedProgramsGiveTheSameAnswerAsGoTest(t *testing.T) {
	t.Parallel()
	const test = "import \"testing\"\n\nfunc TestTwoIsEven(t *testing.T) {\n\tt.Run(\"really\", func(t *testing.T) {\n\t\tif Two()%2 != 0 {\n\t\t\tt.Errorf(\"Two() = %d\", Two())\n\t\t}\n\t})\n}\n"
	dir, bins := t.TempDir(), t.TempDir()
	write := func(name, text string) {
		if err := writeFile(filepath.Join(dir, name), []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module m\n\ngo 1.27\n")
	write("plain/plain.go", "package plain\n")
	for _, name := range []string{"a/store", "b/store"} { // two packages with one name
		write(name+"/store_test.go", "package store\n\n"+test)
	}
	good := "package store\n\nfunc Two() int { return 2 }\n"
	write("b/store/store.go", good)
	for _, c := range []struct{ name, code string }{
		{"passes", good},
		{"fails", "package store\n\nfunc Two() int { return 3 }\n"},
		{"panics", "package store\n\nfunc Two() int { panic(\"no\") }\n"},
		{"doesn't compile", "package store\n\nfunc Two() int { return two }\n"},
		{"passes again", good},
	} {
		write("a/store/store.go", c.code)
		want, _, err := goTest(t.Context(), dir, "-race", "-cpu=1,2", "./...")
		if err != nil {
			t.Fatal(err)
		}
		delete(want, "m/plain") // has no tests, so there's no program for it
		got, _, err := goTestSaved(t.Context(), dir, bins, true, "1,2")
		if err != nil {
			t.Fatal(err)
		}
		delete(got, "m/plain")
		for pkg := range want {
			if got[pkg] == nil || !slices.EqualFunc(got[pkg].Rules, want[pkg].Rules, func(a, b Rule) bool {
				return a.Name == b.Name && a.OK == b.OK && slices.Equal(a.Details, b.Details)
			}) || got[pkg].Panicked != want[pkg].Panicked || !slices.Equal(got[pkg].Build, want[pkg].Build) {
				t.Errorf("%s: %s is %+v; go test says %+v", c.name, pkg, got[pkg], want[pkg])
			}
		}
		if len(got) != len(want) {
			t.Errorf("%s: %d packages; go test has %d", c.name, len(got), len(want))
		}
	}
}

func TestDiffShowsOnlyWhatChanged(t *testing.T) {
	t.Parallel()
	if got := diffLines("a\nb\nc\n", "a\nb\nc\n"); got != nil {
		t.Errorf("equal files gave %q", got)
	}
	got := diffLines("1\n2\n3\n4\n5\n6\nold\n", "1\n2\n3\n4\n5\n6\nnew\n")
	if want := []string{"  ⋮", "  5", "  6", "- old", "+ new"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := diffLines("", "x\n"); !slices.Equal(got, []string{"+ x"}) {
		t.Errorf("a missing file gave %q", got)
	}
}

func TestNames(t *testing.T) {
	t.Parallel()
	const events = `{"Action":"run","Package":"p","Test":"TestVendorErrorIsReturned"}
{"Action":"pass","Package":"p","Test":"TestVendorErrorIsReturned"}
{"Action":"run","Package":"p","Test":"TestTotal"}
{"Action":"run","Package":"p","Test":"TestTotal/an_empty_cart_costs_nothing"}
{"Action":"pass","Package":"p","Test":"TestTotal/an_empty_cart_costs_nothing"}
{"Action":"run","Package":"p","Test":"TestTotal/GET_/carts/1_shows_the_total"}
{"Action":"pass","Package":"p","Test":"TestTotal/GET_/carts/1_shows_the_total"}
{"Action":"pass","Package":"p","Test":"TestTotal"}
`
	reports, _, err := parse(strings.NewReader(events), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, rule := range reports["p"].Rules {
		got = append(got, rule.Name)
	}
	want := []string{"vendor error is returned", "an empty cart costs nothing", "GET /carts/1 shows the total"}
	if !slices.Equal(got, want) {
		t.Errorf("rules are named %q, want %q", got, want)
	}
}

func TestTheErrorsOfATalkativeTestAreShown(t *testing.T) {
	t.Parallel()
	var output []string
	for i := range 30 {
		output = append(output, fmt.Sprintf("    shop_test.go:%d: looked at shelf %d", i, i))
	}
	details, _ := explain(append(output, "    shop_test.go:40: Total() = 7; want 9"), "")
	if len(details) != maxDetails+1 || !strings.Contains(details[len(details)-1], "want 9") {
		t.Errorf("%d lines are shown, and the last one is %q; want %d lines, and the error at the end", len(details), details[len(details)-1], maxDetails+1)
	}
}
