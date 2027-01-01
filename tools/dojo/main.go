// dojo — an interactive terminal training runner for golang-bible.
//
// Drives every multi-file exercise in exercises/ (including the Disputes DDD
// project) AND the <Lab> challenge of every chapter across
// Parts 1–4, Track Redis, Track Disputes, and Appendix, plus a curated
// 18-lab High-Paying Go Interview Core track.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// sourceBook is the book that this dojo was built from: its code is in
// tools/dojo, two folders below the book's root. So an installed dojo finds the
// book from any folder. It is empty in a build with -trimpath.
func sourceBook() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok || !filepath.IsAbs(file) {
		return ""
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}

const helpText = `GO DOJO — interactive Go training in your own editor and terminal.

Usage:
  dojo                           resume active exercise (or pick a track)
  dojo auto                      zero-thinking Guided Path (starts at basics, auto-advances across tracks)
  dojo path                      see your 5-stage Guided Path roadmap and where you are
  dojo tutorial                  30-second guided walkthrough of how dojo works
  dojo run                       check your solution live, then press ENTER to loop
  dojo start [--catch-up] <name> start a track or jump to an exercise
  dojo tracks                    show every track with progress bars
  dojo list [track]              list exercises inside a track
  dojo progress                  overall progress dashboard
  dojo run -v                    the same, with every failing case and every check
  dojo watch                     run the checks by themselves whenever you save
  dojo book                      start the book, with exercises you can solve in the browser
  dojo install                   put the book in your Applications, so that you can open it with a click (macOS)
  dojo lesson                    open the lesson in your browser
  dojo pair [assistant]          work with Claude Code, Codex, Antigravity or Gemini CLI: it asks, you decide
  dojo pair --files              only write the brief, for the assistant in your editor
  dojo hint                      reveal the next hint
  dojo diff                      diff your code against the reference (or starter)
  dojo solution                  sync the reference solution (backs up yours first)
  dojo reset                     restore current exercise to starter
  dojo next                      advance to the next exercise
  dojo open                      open the exercise in your editor
  dojo doctor                    verify Go, -race, Postgres, and workspace setup
  dojo verify [track...]         verify starters fail and reference solutions pass

In-session keys (single keypress, no need to type commands):
  ENTER run checks (or next exercise after SUCCESS) · w watch · l lesson · o editor · h hint · a pair with your AI · b brief
  v every detail · d diff · s sync reference · x reset · r re-run · p path · t switch track · ? help · q quit

Quick starts:
  dojo start disputes            the big Domain-Driven Go & Event-Driven project
  dojo start interview-core      18 highest-ROI labs for senior Go jobs
  dojo start labs-redis          15 Build Your Own Redis chapter labs

Environment:
  DOJO_BIBLE   path to golang-bible repo (auto-detected)
  DOJO_WORK    editable workspace dir (default ~/Desktop/go-dojo-workspace,
               or ~/go-dojo-workspace without a Desktop folder)
  DOJO_AGENT   command that starts another assistant; its first message is added at the end
  DOJO_EDITOR  editor command for 'o' / 'dojo open' (default $VISUAL, $EDITOR, then Zed or VS Code)
  DOJO_SITE    address of the book in your browser (default: looks on this computer)
`

var errNotPassing = errors.New("checks did not pass")

type App struct {
	catalog     *Catalog
	work        Workspace
	state       *State
	verbose     bool          // print every failing case and every check
	watching    bool          // run the checks on every save
	limit       time.Duration // how long a check may run; zero is the usual limit
	siteURL     string        // where the book runs, once it was looked up
	inFile      *os.File
	inBuf       *bufio.Reader
	out         io.Writer
	p           palette
	interactive bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := execute(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		if !errors.Is(err, errNotPassing) {
			fmt.Fprintln(os.Stderr, "dojo:", err)
		}
		os.Exit(1)
	}
}

func execute(ctx context.Context, args []string, in *os.File, out *os.File) error {
	if len(args) > 0 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(out, helpText)
		return nil
	}

	bibleRoot, err := resolveBibleRoot()
	if err != nil {
		return err
	}
	cat, err := loadCatalog(bibleRoot)
	if err != nil {
		return err
	}
	workRoot, err := resolveWorkRoot()
	if err != nil {
		return err
	}
	work := Workspace{Root: workRoot}
	st, err := work.loadState()
	if err != nil {
		return err
	}

	app := &App{
		catalog:     cat,
		work:        work,
		state:       st,
		inFile:      in,
		inBuf:       bufio.NewReader(in),
		out:         out,
		p:           palette{color: isTTY(out) && os.Getenv("NO_COLOR") == ""},
		interactive: isTTY(in) && isTTY(out),
	}

	if len(args) == 0 {
		if app.state.Current != "" {
			if e, err := app.catalog.find(app.state.Current, app.state); err == nil {
				app.printReady(e, nil, "")
				return app.interactiveLoop(ctx, e, false)
			}
		}
		if app.interactive {
			return app.interactivePickTrack(ctx)
		}
		return app.listTracks("")
	}

	return app.dispatch(ctx, args[0], args[1:])
}

func (a *App) dispatch(ctx context.Context, cmd string, args []string) error {
	if err := refuseInPair(cmd); err != nil {
		return err
	}
	switch cmd {
	case "tracks", "progress":
		return a.listTracks("")
	case "path", "plan", "roadmap":
		return a.showGuidedPath()
	case "auto", "go":
		ex := a.catalog.nextGuidedOpen(a.state)
		if ex == nil {
			return errors.New("no guided path exercises found")
		}
		if err := a.openExercise(ex, false); err != nil {
			return err
		}
		if a.interactive {
			return a.interactiveLoop(ctx, ex, false)
		}
		return nil
	case "list":
		filter := ""
		if len(args) > 0 {
			filter = args[0]
		}
		return a.listTracks(filter)
	case "doctor":
		return a.runDoctor(ctx)
	case "verify":
		return a.cmdVerify(ctx, args)
	case "tutorial", "guide":
		return a.runTutorial(ctx)
	case "start":
		return a.cmdStart(ctx, args)
	case "install":
		return a.installApp()
	case "book":
		return a.serveBook(ctx, len(args) > 0 && args[0] == "-dev")
	case "watch":
		a.watching = true
		if a.state.Current == "" {
			return a.dispatch(ctx, "auto", nil)
		}
	}

	e, err := a.currentExercise()
	if err != nil {
		return err
	}
	switch cmd {
	case "run", "test", "check":
		a.verbose = len(args) > 0 && args[0] == "-v"
		return a.interactiveLoop(ctx, e, true)
	case "watch":
		a.printReady(e, nil, "")
		return a.interactiveLoop(ctx, e, false)
	case "lesson":
		if !a.openLesson(e) {
			return errNotPassing
		}
		return nil
	case "pair", "ai":
		solved, err := a.pair(ctx, e, strings.Join(args, " "))
		if err != nil || !a.interactive {
			return err
		}
		return a.loop(ctx, e, solved)
	case "hint":
		return a.showHint(e)
	case "diff":
		return a.showDiff(e)
	case "solution", "sync":
		return a.syncSolution(e)
	case "reset":
		return a.resetExercise(e)
	case "open":
		a.openInEditor(e)
		return nil
	case "next":
		nextEx, switched := a.catalog.nextAuto(e, a.state)
		if nextEx == nil {
			a.printf("That was the last exercise in %s. Run `dojo tracks` to pick another.\n", e.Track.Title)
			return nil
		}
		if switched {
			a.printf("\n%s Finished %s! Advancing automatically to %s.\n",
				a.p.brightGreen("TRACK COMPLETE!"), a.p.bold(e.Track.Title), a.p.bold(nextEx.Track.Title))
		}
		return a.openExercise(nextEx, false)
	default:
		return fmt.Errorf("unknown command %q (run `dojo help`)", cmd)
	}
}

func (a *App) currentExercise() (*Exercise, error) {
	if a.state.Current == "" {
		return nil, errors.New("no active exercise yet; run `dojo start disputes` or `dojo start interview-core`")
	}
	return a.catalog.find(a.state.Current, a.state)
}

func (a *App) cmdStart(ctx context.Context, args []string) error {
	catchUp := false
	var query string
	for _, arg := range args {
		switch {
		case arg == "--catch-up":
			catchUp = true
		case query == "":
			query = arg
		default:
			return errors.New("usage: dojo start [--catch-up] <track-or-exercise>")
		}
	}
	if query == "" {
		query = a.state.Current
	}
	if query == "" {
		query = "disputes"
	}
	e, err := a.catalog.find(query, a.state)
	if err != nil {
		return err
	}
	if err := a.openExercise(e, catchUp); err != nil {
		return err
	}
	if a.interactive {
		return a.interactiveLoop(ctx, e, false)
	}
	return nil
}

func (a *App) openExercise(e *Exercise, catchUp bool) error {
	var backup string
	if prev := a.checkUnfinishedBefore(e); prev != nil {
		if !catchUp {
			return fmt.Errorf("%s builds on %s, which isn't finished yet.\nFinish %s first, or run `dojo start --catch-up %s` to fill earlier steps from the reference",
				e.ID(), prev.ID(), prev.ID(), e.ID())
		}
		var err error
		backup, err = a.work.catchUp(e)
		if err != nil {
			return err
		}
		for _, step := range e.upTo() {
			if step != e && !a.state.done(step) {
				a.state.Filled[step.ID()] = true
			}
		}
	}

	stats, prepBackup, err := a.work.prepare(e)
	if err != nil {
		return err
	}
	if prepBackup != "" {
		backup = prepBackup
	}
	a.state.Current = e.ID()
	if err := a.work.saveState(a.state); err != nil {
		return err
	}
	if a.state.Pairing {
		if err := a.writePairFiles(e); err != nil {
			return err
		}
	}
	a.printReady(e, stats, backup)
	return nil
}

func resolveBibleRoot() (string, error) {
	candidates := []string{}
	if env := os.Getenv("DOJO_BIBLE"); env != "" {
		candidates = append(candidates, env)
	}
	// The book that dojo came with wins over the current folder, unless
	// DOJO_BIBLE names another one.
	if book := sourceBook(); book != "" {
		candidates = append(candidates, book)
	}
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for {
			candidates = append(candidates, dir)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	for _, c := range candidates {
		if exists(filepath.Join(c, "exercises")) && exists(filepath.Join(c, "content")) {
			return filepath.Abs(c)
		}
	}
	return "", errors.New("could not locate golang-bible repository; set DOJO_BIBLE=/path/to/golang-bible")
}

func resolveWorkRoot() (string, error) {
	if env := os.Getenv("DOJO_WORK"); env != "" {
		return filepath.Abs(env)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if desktop := filepath.Join(home, "Desktop"); exists(desktop) {
		return filepath.Join(desktop, "go-dojo-workspace"), nil
	}
	return filepath.Join(home, "go-dojo-workspace"), nil
}
