package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/version"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	minGoVer  = "go1.27"
	wrapWidth = 84
)

func (a *App) printf(format string, args ...any) {
	fmt.Fprintf(a.out, format, args...)
}

func (a *App) relPath(path string) string {
	cwd, err := os.Getwd()
	if err != nil {
		return path
	}
	if rel, err := filepath.Rel(cwd, path); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

func (a *App) printHeader(e *Exercise) {
	kindLabel := "exercise"
	if e.Track.Kind == kindProject {
		kindLabel = "step"
	} else if e.Track.Kind == kindLab {
		kindLabel = "lab"
	}
	doneInTrack := 0
	for _, ex := range e.Track.Exercises {
		if a.state.done(ex) {
			doneInTrack++
		}
	}
	bar := progressBar(doneInTrack, len(e.Track.Exercises), 12, a.p)
	a.printf("\n%s  %s  %s %s\n",
		a.p.brightCyan("GO DOJO"),
		a.p.bold(e.Track.Title),
		bar,
		a.p.dim(fmt.Sprintf("%s %d/%d", kindLabel, e.Index+1, len(e.Track.Exercises))),
	)
	a.printf("%s\n", a.p.bold(e.Title))
	if stage, pos, total, ok := a.catalog.guidedPosition(e); ok {
		a.printf("%s\n", a.p.dim(fmt.Sprintf("%s · Guided Path %d/%d", stage.Name, pos, total)))
	}
}

func (a *App) printReady(e *Exercise, stats []FileStat, backup string) {
	a.printf("\n")
	if diffBlock := formatDiffStat(stats, a.p); diffBlock != "" {
		a.printf("%s\n", diffBlock)
	}
	if backup != "" {
		a.printf("%s %s\n\n", a.p.yellow("Saved your previous files to:"), a.relPath(backup))
	}

	a.printHeader(e)
	if e.Task != "" {
		a.printf("\n%s\n", wrapText(e.Task, wrapWidth))
	}
	if e.Example != "" {
		a.printf("\n%s %s\n", a.p.cyan("Example:"), wrapText(e.Example, wrapWidth-9))
	}

	a.printf("\n")
	for _, f := range e.Edit {
		full := filepath.Join(a.work.dir(e), filepath.FromSlash(f))
		a.printf("  %s  %s\n", a.p.dim("Edit  "), a.p.bold(a.relPath(full)))
	}
	if e.Lesson != "" {
		a.printf("  %s  %s\n", a.p.dim("Lesson"), a.p.cyan(a.site()+e.Lesson))
	}
	if e.Race {
		a.printf("  %s  %s\n", a.p.dim("Checks"), a.p.dim("race detector enabled (-race)"))
	}
	a.printf("\n%s\n", a.p.green("Exercise ready."))
}

// runCheck runs the checks of an exercise and prints each result as it comes in.
// With fresh, unchanged packages run again as well.
func (a *App) runCheck(ctx context.Context, e *Exercise, fresh bool) (bool, error) {
	if !exists(a.work.dir(e)) {
		if _, _, err := a.work.prepare(e); err != nil {
			return false, err
		}
	}
	restored, err := a.work.syncTests(e)
	if err != nil {
		return false, err
	}
	for _, name := range restored {
		a.printf("%s %s\n", a.p.yellow("Restored modified test file:"), name)
	}

	a.printf("\n%s\n\n", a.p.rule())

	spinLabel := "Running checks..."
	if e.Race {
		spinLabel = "Running checks with -race..."
	}
	sp := startSpinner(ctx, a.out, a.interactive && a.p.color, a.p, spinLabel)

	own, err := ownTests(e)
	if err != nil {
		return false, err
	}
	var ownHeld, ownTotal, earlierHeld, hidden int
	onRule := func(r Rule) {
		mine := len(own) == 0 || own[r.Test]
		if mine {
			ownTotal++
			if r.OK {
				ownHeld++
			}
		} else if r.OK {
			earlierHeld++
			if !a.verbose {
				return
			}
		}
		if r.OK {
			dur := ""
			if r.Elapsed >= 0.01 {
				dur = " " + a.p.dim(fmt.Sprintf("(%.2fs)", r.Elapsed))
			}
			sp.Printf(" %s %s%s\n", a.p.green("✓"), r.Name, dur)
			return
		}
		from := ""
		if !mine {
			from = a.p.dim(" (from an earlier step)")
		}
		sp.Printf(" %s %s%s\n", a.p.red("✗"), r.Name, from)
		details, more := r.Details, 0
		if !a.verbose {
			details, more = firstCase(r.Details)
		}
		for _, d := range details {
			sp.Printf("     %s\n", d)
		}
		if more > 0 {
			hidden += more
			sp.Printf("     %s\n", a.p.dim(fmt.Sprintf("+%d more", more)))
		}
	}

	res, err := a.runRules(ctx, e, fresh, onRule)
	sp.Stop()
	if err != nil {
		return false, err
	}

	if len(res.Build) > 0 {
		a.printf(" %s %s\n", a.p.red("✗"), a.p.red("Build failed"))
		for _, line := range res.Build {
			a.printf("     %s\n", line)
		}
		a.printf("\n%s\n", a.p.rule())
		a.printf("%s %s\n", a.p.red("COMPILE ERROR"), a.p.dim(res.Took.Round(10*time.Millisecond).String()))
		return false, nil
	}

	if earlierHeld > 0 && !a.verbose {
		a.printf(" %s %s\n", a.p.green("✓"), a.p.dim(fmt.Sprintf("%d checks from earlier steps still hold", earlierHeld)))
	}
	if len(res.ExtraLog) > 0 {
		for _, line := range res.ExtraLog[:min(len(res.ExtraLog), 4)] {
			a.printf(" %s\n", a.p.dim(line))
		}
	}

	a.printf("\n%s\n", a.p.rule())
	elapsedStr := res.Took.Round(10 * time.Millisecond).String()

	if !res.passed() {
		a.printf("%s  %s  %s\n",
			a.p.red("NOT YET"),
			fmt.Sprintf("%d of %d checks passed", ownHeld, ownTotal),
			a.p.dim("("+elapsedStr+")"),
		)
		if res.Panicked {
			a.printf("%s\n", a.p.dim("Your code panicked before later rules could run."))
		}
		if os.Getenv(pairEnv) == "" {
			a.printStuck(e, hidden)
		}
		return false, nil
	}

	// Mark completion unless filled from reference.
	if a.state.Filled[e.ID()] {
		a.printf("%s  %s\n", a.p.yellow("REFERENCE PASS"), a.p.dim("(synced from reference — press x to reset and solve it yourself)"))
	} else {
		if err := a.markDone(e); err != nil {
			return true, err
		}
		a.printf("%s  %s  %s\n",
			a.p.brightGreen("SUCCESS"),
			a.p.dim(fmt.Sprintf("All %d checks passed", len(res.Rules))),
			a.p.dim("("+elapsedStr+")"),
		)
	}

	if e.LabFlag != "" {
		a.printf("\n  %s %s\n", a.p.dim("Flag:"), a.p.brightCyan(e.LabFlag))
	}
	if e.Explain != "" {
		a.printf("\n%s\n%s\n", a.p.bold("Before you move on:"), wrapText(e.Explain, wrapWidth))
	}
	if e.hasReference() {
		a.printf("\n%s\n", a.p.dim("You can compare with the reference solution (d) or sync it (s)."))
	}
	return true, nil
}

func (a *App) runRules(ctx context.Context, e *Exercise, fresh bool, onRule func(Rule)) (*CheckResult, error) {
	switch e.Track.Kind {
	case kindLab:
		return runLabProgram(ctx, a.work.dir(e), e.LabExpect, e.Race, onRule)
	case kindExercises:
		return runExerciseTests(ctx, a.work.moduleDir(e), "./"+e.Slug, e.Race, fresh, onRule, a.limit)
	default:
		return runExerciseTests(ctx, a.work.moduleDir(e), "./...", e.Race, fresh, onRule, a.limit)
	}
}

func (a *App) markDone(e *Exercise) error {
	if !a.state.done(e) {
		a.state.Done[e.ID()] = time.Now()
	}
	if e.LabFlag != "" {
		a.state.Flags[e.ID()] = e.LabFlag
	}
	return a.work.saveState(a.state)
}

// printStuck says what helps, right where the reader needs it.
func (a *App) printStuck(e *Exercise, hidden int) {
	var help []string
	if hidden > 0 {
		help = append(help, "v shows every failing case")
	}
	if len(e.Hints) > 0 {
		help = append(help, fmt.Sprintf("h gives hint %d of %d", min(a.state.Hints[e.ID()]+1, len(e.Hints)), len(e.Hints)))
	}
	help = append(help, "a talks it through with your AI")
	a.printf("\n%s\n", a.p.dim("Stuck? "+strings.Join(help, " · ")))
	if e.Lesson != "" {
		a.printf("%s %s\n", a.p.dim("The idea behind it:"), a.p.cyan(a.site()+e.Lesson))
	}
}

// interactiveLoop is the session for one exercise: a single key for each action.
func (a *App) interactiveLoop(ctx context.Context, e *Exercise, runImmediately bool) error {
	passed := false
	if runImmediately {
		var err error
		passed, err = a.runCheck(ctx, e, false)
		if err != nil {
			return err
		}
		if !a.interactive {
			if !passed {
				return errNotPassing
			}
			return nil
		}
	}
	return a.loop(ctx, e, passed)
}

func (a *App) loop(ctx context.Context, e *Exercise, passed bool) error {
	for {
		if passed {
			opts := []string{
				a.p.bold("ENTER") + " next exercise",
			}
			if e.hasReference() {
				opts = append(opts, a.p.bold("s")+" sync reference", a.p.bold("d")+" diff")
			}
			opts = append(opts, a.p.bold("r")+" re-run", a.p.bold("t")+" tracks", a.p.bold("?")+" help", a.p.bold("q")+" quit")
			a.printf("\n%s ", a.p.dim("Press ")+strings.Join(opts, a.p.dim(" · ")))
		} else if !a.watching || !a.interactive {
			opts := []string{
				a.p.bold("ENTER") + " run solution",
				a.p.bold("w") + " watch",
				a.p.bold("l") + " lesson",
				a.p.bold("o") + " editor",
				a.p.bold("h") + " hint",
				a.p.bold("a") + " AI pair",
			}
			opts = append(opts, a.p.bold("?")+" all keys", a.p.bold("q")+" quit")
			a.printf("\n%s ", a.p.dim("Press ")+strings.Join(opts, a.p.dim(" · ")))
		}

		var key keyEvent
		var err error
		if a.watching && a.interactive && !passed {
			key, passed, err = a.watch(ctx, e)
		} else {
			key, _, err = readKey(a.inFile, a.inBuf, a.interactive)
		}
		a.printf("\n")
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}

		switch key {
		case keyQuit:
			return nil
		case keyEnter:
			if passed {
				nextEx, switched := a.catalog.nextAuto(e, a.state)
				if nextEx == nil {
					a.printf("\n%s You finished every exercise in %s! Run `dojo tracks` to pick another track.\n",
						a.p.brightGreen("TRACK COMPLETE!"), a.p.bold(e.Track.Title))
					return nil
				}
				if switched {
					a.printf("\n%s You finished %s! Moving automatically to %s...\n",
						a.p.brightGreen("TRACK COMPLETE!"), a.p.bold(e.Track.Title), a.p.bold(nextEx.Track.Title))
				}
				if err := a.openExercise(nextEx, false); err != nil {
					return err
				}
				e = nextEx
				passed = false
				continue
			}
			passed, err = a.runCheck(ctx, e, false)
			if err != nil {
				return err
			}
		case keyRerun:
			passed, err = a.runCheck(ctx, e, true)
			if err != nil {
				return err
			}
		case keyWatch:
			a.watching = !a.watching
			if !a.watching {
				a.printf("%s\n", a.p.dim("Checks run when you press ENTER again."))
			}
		case keyLesson:
			a.openLesson(e)
		case keyVerbose:
			a.verbose = true
			passed, err = a.runCheck(ctx, e, false)
			a.verbose = false
			if err != nil {
				return err
			}
		case keyPair:
			if passed, err = a.pair(ctx, e, ""); err != nil {
				a.printf("%s\n", a.p.yellow(err.Error()))
			}
			if ctx.Err() != nil {
				return nil
			}
		case keyHint:
			if err := a.showHint(e); err != nil {
				return err
			}
		case keyBrief:
			a.printReady(e, nil, "")
		case keyDiff:
			if err := a.showDiff(e); err != nil {
				return err
			}
		case keySync:
			if err := a.syncSolution(e); err != nil {
				return err
			}
			passed = false
		case keyReset:
			if err := a.resetExercise(e); err != nil {
				return err
			}
			passed = false
		case keyOpen:
			a.openInEditor(e)
		case keyTracks:
			return a.interactivePickTrack(ctx)
		case keyPath:
			_ = a.showGuidedPath()
		case keyHelp:
			a.printShortcutCheatSheet()
		case keyNext:
			if !passed {
				a.printf("%s\n", a.p.yellow("Not passing yet. Solve it first, or use `dojo next` from the CLI to skip ahead."))
				continue
			}
			nextEx, switched := a.catalog.nextAuto(e, a.state)
			if nextEx == nil {
				a.printf("\n%s You finished every exercise in %s!\n", a.p.brightGreen("TRACK COMPLETE!"), a.p.bold(e.Track.Title))
				return nil
			}
			if switched {
				a.printf("\n%s You finished %s! Moving automatically to %s...\n",
					a.p.brightGreen("TRACK COMPLETE!"), a.p.bold(e.Track.Title), a.p.bold(nextEx.Track.Title))
			}
			if err := a.openExercise(nextEx, false); err != nil {
				return err
			}
			e = nextEx
			passed = false
		default:
			a.printf("%s\n", a.p.dim("Unknown key. Press ENTER to run, h for hint, ? for help, or q to quit."))
		}
	}
}

func (a *App) printShortcutCheatSheet() {
	a.printf("\n%s  %s\n%s\n", a.p.brightCyan("GO DOJO"), a.p.bold("In-Session Shortcuts"), a.p.longRule())
	rows := [][2]string{
		{"ENTER", "Run your checks (or advance to the next step after SUCCESS)"},
		{"w", "Watch: run the checks by themselves whenever you save"},
		{"l", "Open the lesson in your browser"},
		{"o", "Open the exercise in your editor"},
		{"h", "Reveal the next progressive hint"},
		{"a", "Work on it with your own AI assistant: it asks, and you decide"},
		{"v", "Run the checks and show every failing case"},
		{"b", "Re-print the exercise brief, example, and file path"},
		{"d", "Diff your code against the reference solution (or starter)"},
		{"s", "Sync the reference solution into your file (backs up yours first)"},
		{"x", "Reset the exercise back to starter (backs up yours first)"},
		{"r", "Run every check again, also for code that didn't change"},
		{"p", "Show your 5-stage Guided Path progress"},
		{"t", "Switch to another track"},
		{"q", "Quit cleanly (progress is saved automatically)"},
	}
	for _, r := range rows {
		a.printf("  %s  %s\n", a.p.bold(fmt.Sprintf("%-6s", r[0])), r[1])
	}
	a.printf("\n  %s %s\n", a.p.dim("Workspace:"), a.relPath(a.work.Root))
}

func (a *App) runTutorial(ctx context.Context) error {
	a.printf("\n%s  %s\n%s\n", a.p.brightCyan("GO DOJO"), a.p.bold("Quick Start Tutorial (30 seconds)"), a.p.longRule())

	a.printf("\n%s\n", a.p.bold("1. Zero manual folder setup"))
	a.printf("%s\n", wrapText(
		"You do NOT need to create a folder or copy code from the website. Dojo manages everything automatically inside "+a.relPath(a.work.Root)+" — creating go.mod, starter files, acceptance tests, progress state (.dojo/state.json), and automatic backups (.dojo/backups/) before ever overwriting your edits.",
		wrapWidth,
	))

	a.printf("\n%s\n", a.p.bold("2. The 4-step training loop"))
	a.printf("  %s  Pick a track with %s (or %s)\n", a.p.cyan("Step 1:"), a.p.bold("dojo"), a.p.bold("dojo start disputes"))
	a.printf("  %s  Press %s (or open the printed Edit path) in VS Code / GoLand / your editor\n", a.p.cyan("Step 2:"), a.p.bold("o"))
	a.printf("  %s  Fix the code and save; switch back here and press %s to run live checks\n", a.p.cyan("Step 3:"), a.p.bold("ENTER"))
	a.printf("  %s  Turn every %s into %s until you see %s, then press %s for the next step\n",
		a.p.cyan("Step 4:"), a.p.red("✗"), a.p.green("✓"), a.p.brightGreen("SUCCESS"), a.p.bold("ENTER"))

	a.printf("\n%s\n", a.p.bold("3. Which track should you start with?"))
	a.printf("  %s  Step-by-step Domain-Driven Go & Event-Driven service (best for real backend mastery)\n", a.p.cyan(fmt.Sprintf("%-16s", "disputes")))
	a.printf("  %s  18 highest-ROI labs for senior Go jobs (concurrency, SQL, HTTP, errors, ledgers)\n", a.p.cyan(fmt.Sprintf("%-16s", "interview-core")))
	a.printf("  %s  15 Build Your Own Redis labs (TCP, RESP, locks, AOF durability)\n", a.p.cyan(fmt.Sprintf("%-16s", "labs-redis")))
	a.printf("  %s  The lab of every chapter in the book\n", a.p.cyan(fmt.Sprintf("%-16s", "labs-part-1..4")))

	a.printf("\n%s\n", a.p.bold("4. Useful commands anytime"))
	a.printf("  %s  see every track & progress bars\n", a.p.bold(fmt.Sprintf("%-28s", "dojo tracks")))
	a.printf("  %s  list every step inside a track\n", a.p.bold(fmt.Sprintf("%-28s", "dojo list disputes")))
	a.printf("  %s  jump straight to chapter 8 of disputes\n", a.p.bold(fmt.Sprintf("%-28s", "dojo start --catch-up disputes/08")))
	a.printf("  %s  check Go, -race, Postgres & workspace\n", a.p.bold(fmt.Sprintf("%-28s", "dojo doctor")))
	a.printf("  %s  press inside any session for the key cheat sheet\n", a.p.bold(fmt.Sprintf("%-28s", "?")))

	if !a.interactive {
		a.printf("\n%s\n", a.p.green("Ready! Run `dojo` in your terminal to pick a track and begin."))
		return nil
	}

	a.printf("\n%s ", a.p.dim("Start right now? Press [1] disputes · [2] interview-core · [t] all tracks · [q] exit ›"))
	line, err := a.inBuf.ReadString('\n')
	if err != nil {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "1":
		ex, err := a.catalog.find("disputes", a.state)
		if err != nil {
			return err
		}
		if err := a.openExercise(ex, false); err != nil {
			return err
		}
		return a.interactiveLoop(ctx, ex, false)
	case "2", "":
		ex, err := a.catalog.find("interview-core", a.state)
		if err != nil {
			return err
		}
		if err := a.openExercise(ex, false); err != nil {
			return err
		}
		return a.interactiveLoop(ctx, ex, false)
	case "t":
		return a.interactivePickTrack(ctx)
	default:
		return nil
	}
}

func (a *App) showHint(e *Exercise) error {
	if len(e.Hints) == 0 {
		a.printf("%s\n", a.p.dim("No hints recorded for this exercise."))
		return nil
	}
	shown := min(a.state.Hints[e.ID()]+1, len(e.Hints))
	a.printf("\n")
	for i, h := range e.Hints[:shown] {
		a.printf("  %s %s\n", a.p.cyan(fmt.Sprintf("Hint %d/%d:", i+1, len(e.Hints))), wrapText(h, wrapWidth-12))
	}
	a.state.Hints[e.ID()] = shown
	return a.work.saveState(a.state)
}

func (a *App) showDiff(e *Exercise) error {
	if !e.hasReference() {
		// Fallback if a chapter lab has no reference yet: diff current main.go against starter snapshot.
		snapPath := filepath.Join(a.work.snapshotDir(e), "main.go")
		curPath := filepath.Join(a.work.dir(e), "main.go")
		orig, err1 := os.ReadFile(snapPath)
		cur, err2 := os.ReadFile(curPath)
		if err1 != nil || err2 != nil {
			a.printf("%s\n", a.p.dim("No diff available yet."))
			return nil
		}
		lines := unifiedDiff(string(orig), string(cur))
		if len(lines) == 0 {
			a.printf("\n%s\n", a.p.dim("No edits to main.go yet compared to the starter."))
			return nil
		}
		a.printf("\n%s\n", a.p.bold("main.go   - starter   + yours"))
		a.printColoredDiff(lines)
		return nil
	}

	if e.Track.Kind == kindLab {
		curPath := filepath.Join(a.work.dir(e), "main.go")
		got, err := os.ReadFile(curPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		lines := unifiedDiff(string(got), e.LabReference)
		a.printf("\n")
		if len(lines) == 0 {
			a.printf("%s\n", a.p.green("Your code matches the reference solution."))
			return nil
		}
		a.printf("%s\n", a.p.bold("main.go   - yours   + reference"))
		a.printColoredDiff(lines)
		a.printf("\n%s\n", a.p.dim("The reference is just one valid solution — any code that satisfies the rules passes."))
		return nil
	}

	names, err := listFiles(e.referenceDir())
	if err != nil {
		return err
	}
	same := true
	a.printf("\n")
	for _, name := range names {
		want, err := os.ReadFile(filepath.Join(e.referenceDir(), name))
		if err != nil {
			return err
		}
		got, err := os.ReadFile(filepath.Join(a.work.dir(e), name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		lines := unifiedDiff(string(got), string(want))
		if len(lines) == 0 {
			continue
		}
		same = false
		a.printf("%s\n", a.p.bold(filepath.ToSlash(name)+"   - yours   + reference"))
		a.printColoredDiff(lines)
		a.printf("\n")
	}
	if same {
		a.printf("%s\n", a.p.green("Your code matches the reference solution."))
	} else {
		a.printf("%s\n", a.p.dim("The reference is just one valid solution — any code that satisfies the rules passes."))
	}
	return nil
}

func (a *App) printColoredDiff(lines []string) {
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "- "):
			a.printf("  %s\n", a.p.red(line))
		case strings.HasPrefix(line, "+ "):
			a.printf("  %s\n", a.p.green(line))
		default:
			a.printf("  %s\n", a.p.dim(line))
		}
	}
}

func (a *App) syncSolution(e *Exercise) error {
	stats, saved, err := a.work.solve(e)
	if err != nil {
		a.printf("%s\n", a.p.yellow(err.Error()))
		return nil
	}
	if !a.state.done(e) {
		a.state.Filled[e.ID()] = true
	}
	if err := a.work.saveState(a.state); err != nil {
		return err
	}
	a.printf("\n%s", formatDiffStat(stats, a.p))
	if saved != "" {
		a.printf("%s %s\n", a.p.dim("Your previous code was backed up to"), a.relPath(saved))
	}
	a.printf("%s\n", a.p.yellow("Reference solution synced. Study it, then press x to reset and write it yourself."))
	return nil
}

func (a *App) resetExercise(e *Exercise) error {
	saved, err := a.work.reset(e)
	if err != nil {
		return err
	}
	delete(a.state.Filled, e.ID())
	if err := a.work.saveState(a.state); err != nil {
		return err
	}
	a.printf("\n%s reset to starter.", a.p.bold(e.ID()))
	if saved != "" {
		a.printf(" %s %s", a.p.dim("Previous attempt saved to"), a.relPath(saved))
	}
	a.printf("\n")
	return nil
}

func (a *App) listTracks(filterTrack string) error {
	if filterTrack != "" {
		t := a.catalog.track(filterTrack)
		if t == nil {
			return fmt.Errorf("unknown track %q (run `dojo tracks` to see all tracks)", filterTrack)
		}
		a.printf("\n%s  %s\n%s\n\n", a.p.bold(t.Title), a.p.cyan(t.ID), wrapText(t.About, wrapWidth))
		for _, e := range t.Exercises {
			mark := a.p.dim("·")
			if a.state.done(e) {
				mark = a.p.green("✓")
			} else if a.state.Filled[e.ID()] {
				mark = a.p.yellow("○")
			}
			here := ""
			if a.state.Current == e.ID() {
				here = a.p.brightCyan("  ← active")
			}
			a.printf("  %s %-34s %s%s\n", mark, e.Slug, e.Title, here)
		}
		a.printf("\n%s\n", a.p.dim("Start any step: dojo start "+t.ID+"/<slug>"))
		return nil
	}

	groupOrder := []string{
		"Projects (Multi-file Go)",
		"Curated Career Track",
		"Core Go Drills",
		"Chapter Labs (One per Chapter)",
	}
	totalDone, totalAll := 0, 0
	a.printf("\n%s  %s\n%s\n", a.p.brightCyan("GO DOJO"), a.p.bold("Training Tracks"), a.p.longRule())
	for _, g := range groupOrder {
		var groupTracks []*Track
		for _, t := range a.catalog.Tracks {
			if t.Group == g {
				groupTracks = append(groupTracks, t)
			}
		}
		if len(groupTracks) == 0 {
			continue
		}
		a.printf("\n%s\n", a.p.bold(g))
		for _, t := range groupTracks {
			done := 0
			for _, e := range t.Exercises {
				if a.state.done(e) {
					done++
				}
			}
			totalDone += done
			totalAll += len(t.Exercises)
			bar := progressBar(done, len(t.Exercises), 14, a.p)
			a.printf("  %s %s %3d/%-3d  %s\n", a.p.cyan(fmt.Sprintf("%-16s", t.ID)), bar, done, len(t.Exercises), t.Title)
		}
	}
	a.printf("\n%s\n", a.p.dim(fmt.Sprintf("Total progress: %d/%d exercises completed · workspace: %s · book: %s", totalDone, totalAll, a.relPath(a.work.Root), a.relPath(a.catalog.BibleRoot))))
	a.printf("%s\n", a.p.dim("Run `dojo start disputes` (the big DDD project) or `dojo start interview-core` (18 high-ROI labs)."))
	return nil
}

// interactivePickTrack shows every track grouped cleanly and lets the user
// pick by number (1..N) or type any track/exercise name (e.g. disputes/08).
func (a *App) interactivePickTrack(ctx context.Context) error {
	groupOrder := []string{
		"Projects (Multi-file Go)",
		"Curated Career Track",
		"Core Go Drills",
		"Chapter Labs (One per Chapter)",
	}
	var ordered []*Track
	a.printf("\n%s  %s\n%s\n", a.p.brightCyan("GO DOJO"), a.p.bold("All Training Tracks"), a.p.longRule())
	a.printf("\n%s\n", a.p.bold("Recommended (Zero Thinking)"))
	nextAuto := a.catalog.nextGuidedOpen(a.state)
	nextHint := "starts at basics, auto-advances across all stages"
	if nextAuto != nil {
		nextHint = "next up: " + nextAuto.ID() + " (" + nextAuto.Title + ")"
	}
	a.printf("  %s  %s  %s\n", a.p.bold("[ 0]"), a.p.brightGreen(fmt.Sprintf("%-16s", "auto")), nextHint)
	for _, g := range groupOrder {
		var groupTracks []*Track
		for _, t := range a.catalog.Tracks {
			if t.Group == g {
				groupTracks = append(groupTracks, t)
			}
		}
		if len(groupTracks) == 0 {
			continue
		}
		a.printf("\n%s\n", a.p.bold(g))
		for _, t := range groupTracks {
			ordered = append(ordered, t)
			idx := len(ordered)
			done := 0
			for _, e := range t.Exercises {
				if a.state.done(e) {
					done++
				}
			}
			a.printf("  %s  %s %s %3d/%-3d  %s\n",
				a.p.bold(fmt.Sprintf("[%2d]", idx)),
				a.p.cyan(fmt.Sprintf("%-16s", t.ID)),
				progressBar(done, len(t.Exercises), 12, a.p),
				done, len(t.Exercises),
				t.Title,
			)
		}
	}
	a.printf("\n%s ", a.p.dim("Pick 0 (auto) or 1-"+strconv.Itoa(len(ordered))+", type track/step name, or q to quit ›"))
	line, err := a.inBuf.ReadString('\n')
	if err != nil {
		return nil
	}
	tok := strings.TrimSpace(line)
	if tok == "" || strings.EqualFold(tok, "q") {
		return nil
	}
	var ex *Exercise
	if tok == "0" || strings.EqualFold(tok, "auto") {
		ex = a.catalog.nextGuidedOpen(a.state)
		if ex == nil {
			return errors.New("no guided path exercises found")
		}
	} else if idx, nerr := strconv.Atoi(tok); nerr == nil && idx >= 1 && idx <= len(ordered) {
		ex = nextOpen(ordered[idx-1], a.state)
	} else {
		ex, err = a.catalog.find(tok, a.state)
		if err != nil {
			return err
		}
	}
	if err := a.openExercise(ex, false); err != nil {
		return err
	}
	return a.interactiveLoop(ctx, ex, false)
}

func (a *App) runDoctor(ctx context.Context) error {
	a.printf("\n%s  %s\n%s\n\n", a.p.brightCyan("GO DOJO"), a.p.bold("Environment Check"), a.p.longRule())
	healthy := true
	check := func(ok bool, good, bad string) {
		if ok {
			a.printf("  %s %s\n", a.p.green("✓"), good)
			return
		}
		healthy = false
		a.printf("  %s %s\n", a.p.red("✗"), bad)
	}
	info := func(ok bool, good, note string) {
		if ok {
			a.printf("  %s %s\n", a.p.green("✓"), good)
			return
		}
		a.printf("  %s %s\n", a.p.yellow("•"), note)
	}

	out, err := exec.CommandContext(ctx, "go", "env", "GOVERSION").Output()
	gov := strings.TrimSpace(string(out))
	check(err == nil && version.Compare(gov, minGoVer) >= 0,
		gov+" installed",
		fmt.Sprintf("Go %s+ required, found %s", strings.TrimPrefix(minGoVer, "go"), cmp.Or(gov, "none")),
	)

	check(exists(filepath.Join(a.catalog.BibleRoot, "exercises")) && exists(filepath.Join(a.catalog.BibleRoot, "content")),
		"Bible catalog: "+a.relPath(a.catalog.BibleRoot)+fmt.Sprintf(" (%d tracks, %d exercises)", len(a.catalog.Tracks), len(a.catalog.all())),
		"Bible repository not found; set DOJO_BIBLE=/path/to/golang-bible",
	)

	probe := a.work.meta("probe")
	werr := errors.Join(writeFile(probe, []byte("ok")), os.Remove(probe))
	check(werr == nil,
		"Workspace writable: "+a.relPath(a.work.Root),
		fmt.Sprintf("Cannot write workspace %s: %v", a.work.Root, werr),
	)

	raceOK, rerr := probeRace(ctx)
	check(raceOK, "Go race detector (-race) works", fmt.Sprintf("Race detector failed: %v", rerr))

	_, pgErr := exec.LookPath("postgres")
	_, dockerErr := exec.LookPath("docker")
	info(pgErr == nil, "PostgreSQL available locally (for disputes ch03+ DB steps)", "PostgreSQL not in PATH (needed only for DB-backed disputes steps; all pure-Go & lab tracks work without it)")
	info(dockerErr == nil, "Docker available locally", "Docker not in PATH (optional)")

	a.printf("\n")
	if !healthy {
		return errors.New("fix the ✗ checks above and re-run `dojo doctor`")
	}
	a.printf("%s\n", a.p.green("Everything is ready. Run `dojo start disputes` or `dojo start interview-core`."))
	return nil
}

func probeRace(ctx context.Context) (bool, error) {
	dir, err := os.MkdirTemp("", "dojo-race-*")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	if err := errors.Join(
		writeFile(filepath.Join(dir, "go.mod"), []byte("module probe\n\ngo 1.27\n")),
		writeFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}\n")),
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

func (a *App) checkUnfinishedBefore(e *Exercise) *Exercise {
	if e.Track.Kind != kindProject {
		return nil
	}
	for _, step := range e.upTo() {
		if step != e && !a.state.settled(step) {
			return step
		}
	}
	return nil
}

// Helper to verify we never leak unused imports.
var _ = slices.Contains[[]string, string]

func (a *App) showGuidedPath() error {
	a.printf("\n%s  %s\n%s\n", a.p.brightCyan("GO DOJO"), a.p.bold("Guided Zero-to-Job Path"), a.p.longRule())
	nextEx := a.catalog.nextGuidedOpen(a.state)
	totalDone, totalAll := 0, 0
	for _, stage := range guidedPath {
		a.printf("\n%s\n  %s\n", a.p.bold(stage.Name), a.p.dim(stage.Why))
		for _, id := range stage.Tracks {
			t := a.catalog.track(id)
			if t == nil {
				continue
			}
			done := 0
			for _, ex := range t.Exercises {
				if a.state.done(ex) {
					done++
				}
			}
			totalDone += done
			totalAll += len(t.Exercises)
			marker := ""
			if nextEx != nil && nextEx.Track.ID == t.ID {
				marker = a.p.brightCyan("  ← next (" + nextEx.Slug + ")")
			}
			a.printf("  %s %s %3d/%-3d  %s%s\n",
				a.p.cyan(fmt.Sprintf("%-16s", t.ID)),
				progressBar(done, len(t.Exercises), 12, a.p),
				done, len(t.Exercises),
				t.Title,
				marker,
			)
		}
	}
	a.printf("\n%s\n", a.p.dim(fmt.Sprintf("Guided Path progress: %d/%d completed.", totalDone, totalAll)))
	if nextEx != nil {
		a.printf("%s\n", a.p.green("Run `dojo auto` to jump straight into "+nextEx.ID()+" — dojo auto-advances across tracks when you press ENTER."))
	}
	return nil
}
