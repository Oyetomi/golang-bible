// Bible guides a reader through the practice exercises: it sets up the files,
// runs the acceptance tests and shows them as a checklist of rules. Everything
// happens on this computer.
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
	"time"
)

const usage = `Practice Go by making small failing programs pass.

  start [name]   begin or continue; name is a track or an exercise
  run            check your code (then ENTER checks it again)
  hint           show one more hint
  diff           compare your code with the reference
  solution       put the reference in place; your version is saved first
  next           go to the next exercise
  reset          start this exercise again; your version is saved first
  list           every track and exercise
  progress       how far you are
  doctor         check that this computer has what the exercises need

Your code goes in my-work/. Set BIBLE_WORK to keep it somewhere else.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		if !errors.Is(err, errNotPassing) {
			fmt.Fprintln(os.Stderr, "bible:", err)
		}
		os.Exit(1)
	}
}

// errNotPassing makes `run` exit with 1 in scripts; the report is already printed.
var errNotPassing = errors.New("not every rule holds yet")

// An App is one command's view of the catalog, the workspace and the terminal.
type App struct {
	catalog *Catalog
	work    Workspace
	state   *State
	root    string
	in      *bufio.Reader
	out     io.Writer
	style   style
	asks    bool // a person is typing, so prompts make sense
}

func run(ctx context.Context, args []string, in *os.File, out *os.File) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(out, usage)
		return nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	root, err := findRoot(cwd)
	if err != nil {
		return err
	}
	catalog, err := loadCatalog(filepath.Join(root, "exercises"))
	if err != nil {
		return err
	}
	work := os.Getenv("BIBLE_WORK")
	if work == "" {
		work = filepath.Join(root, "my-work")
	}
	if work, err = filepath.Abs(work); err != nil {
		return err
	}
	a := &App{catalog: catalog, work: Workspace{Root: work}, root: root, in: bufio.NewReader(in), out: out,
		style: style{color: isTerminal(out) && os.Getenv("NO_COLOR") == ""}, asks: isTerminal(in) && isTerminal(out)}
	if a.state, err = a.work.load(); err != nil {
		return err
	}
	return a.command(ctx, args[0], args[1:])
}

func (a *App) command(ctx context.Context, name string, args []string) error {
	switch name {
	case "list":
		return a.list()
	case "progress":
		return a.progress()
	case "doctor":
		return a.doctor(ctx)
	case "verify":
		return verifyAll(ctx, a.catalog, a.root, args, a.out)
	case "start":
		return a.start(args)
	}
	e, err := a.current()
	if err != nil {
		return err
	}
	switch name {
	case "run":
		return a.runLoop(ctx, e)
	case "hint":
		return a.hint(e)
	case "diff":
		return a.diff(e)
	case "solution":
		return a.solution(e)
	case "next":
		return a.next(e)
	case "reset":
		return a.reset(e)
	}
	return fmt.Errorf("there is no command %q; run without arguments to see them all", name)
}

func (a *App) current() (*Exercise, error) {
	if a.state.Current == "" {
		return nil, errors.New("nothing started yet; try `start` first")
	}
	return a.catalog.find(a.state.Current, a.state)
}

func (a *App) start(args []string) error {
	catchUp := false
	var name string
	for _, arg := range args {
		switch {
		case arg == "--catch-up":
			catchUp = true
		case name == "":
			name = arg
		default:
			return errors.New("start takes one track or exercise")
		}
	}
	if name == "" {
		name = a.state.Current
	}
	if name == "" {
		name = a.catalog.Tracks[0].ID
	}
	e, err := a.catalog.find(name, a.state)
	if err != nil {
		return err
	}
	return a.open(e, catchUp)
}

// open prepares an exercise, makes it current and prints its task.
func (a *App) open(e *Exercise, catchUp bool) error {
	if open := a.unfinishedBefore(e); open != nil {
		if !catchUp {
			return fmt.Errorf("%s builds on %s, which isn't finished.\nFinish that one first, or run `start --catch-up %s` to fill in the earlier steps from the reference",
				e.ID(), open.ID(), e.ID())
		}
		saved, err := a.work.catchUp(e)
		if err != nil {
			return err
		}
		if saved != "" {
			a.printf("Your files were saved in %s\n", a.rel(saved))
		}
		for _, step := range e.upTo() {
			if step != e && !a.state.done(step) {
				a.state.Filled[step.ID()] = true
			}
		}
	}
	saved, err := a.work.prepare(e)
	if err != nil {
		return err
	}
	if saved != "" {
		a.printf("This step changes files that you already have. Yours were saved in %s\n", a.rel(saved))
	}
	a.state.Current = e.ID()
	if err := a.work.save(a.state); err != nil {
		return err
	}
	a.brief(e)
	return nil
}

func (a *App) unfinishedBefore(e *Exercise) *Exercise {
	for _, step := range e.upTo() {
		if step != e && !a.state.settled(step) {
			return step
		}
	}
	return nil
}

// check runs the tests once and prints the checklist.
func (a *App) check(ctx context.Context, e *Exercise) (bool, error) {
	if !exists(a.work.dir(e)) {
		if _, err := a.work.prepare(e); err != nil {
			return false, err
		}
	}
	changed, err := a.work.syncTests(e)
	if err != nil {
		return false, err
	}
	for _, name := range changed {
		a.printf("%s had been edited, so the original was put back. Your copy is in %s\n", name, a.rel(a.work.meta("backups")))
	}
	args := []string{"-timeout=60s"}
	if e.Race {
		args = append(args, "-race")
	}
	target := "./..."
	if e.Track.Kind == kindExercises {
		target = "./" + e.Slug
	}
	started := time.Now()
	reports, order, err := goTest(ctx, a.work.module(e), append(args, target)...)
	if err != nil {
		return false, err
	}
	report := merge(reports, order)
	a.report(report, time.Since(started))
	if !report.passed() {
		return false, nil
	}
	if a.state.Filled[e.ID()] {
		a.printf("%s\n", a.style.dim("This is the reference, so it doesn't count as finished. `reset` and write it yourself."))
	} else if !a.state.done(e) {
		a.state.Done[e.ID()] = time.Now()
		if err := a.work.save(a.state); err != nil {
			return true, err
		}
	}
	a.printf("\n%s %s\n", a.style.bold("Before you move on:"), e.Explain)
	return true, nil
}

func (a *App) runLoop(ctx context.Context, e *Exercise) error {
	for {
		a.heading(e)
		passed, err := a.check(ctx, e)
		if err != nil {
			return err
		}
		if !a.asks {
			if !passed {
				return errNotPassing
			}
			return nil
		}
		if again, err := a.prompt(e, passed); err != nil || !again {
			return err
		}
		if e, err = a.current(); err != nil {
			return err
		}
	}
}

// prompt asks what to do after a check. It reports whether to check again.
func (a *App) prompt(e *Exercise, passed bool) (again bool, err error) {
	for {
		if passed {
			a.printf("\n%s ", a.style.dim("n next · d compare with the reference · ENTER check again · q quit ›"))
		} else {
			a.printf("\n%s ", a.style.dim("ENTER check again · h hint · d compare with the reference · q quit ›"))
		}
		line, err := a.in.ReadString('\n')
		if err != nil {
			a.printf("\n")
			return false, nil // the terminal closed, or Ctrl-D
		}
		switch line = trimLine(line); {
		case line == "":
			return true, nil
		case line == "q":
			return false, nil
		case line == "h":
			err = a.hint(e)
		case line == "d":
			err = a.diff(e)
		case line == "n" && passed:
			if a.catalog.next(e) == nil {
				return false, a.next(e)
			}
			if err := a.next(e); err != nil {
				return false, err
			}
			if e, err = a.current(); err != nil {
				return false, err
			}
			passed = false
			continue
		case line == "n":
			a.printf("Some rules don't hold yet. Use `next` from the command line to skip ahead.\n")
		default:
			a.printf("Type one of the letters shown, then ENTER.\n")
		}
		if err != nil {
			return false, err
		}
	}
}

func (a *App) next(e *Exercise) error {
	n := a.catalog.next(e)
	if n == nil {
		a.printf("That was the last exercise. `progress` shows what is still open.\n")
		return nil
	}
	return a.open(n, false)
}

func (a *App) hint(e *Exercise) error {
	shown := min(a.state.Hints[e.ID()]+1, len(e.Hints))
	for i, hint := range e.Hints[:shown] {
		a.printf("%s %s\n", a.style.bold(fmt.Sprintf("Hint %d of %d.", i+1, len(e.Hints))), hint)
	}
	a.state.Hints[e.ID()] = shown
	return a.work.save(a.state)
}

func (a *App) diff(e *Exercise) error {
	names, err := listFiles(e.reference())
	if err != nil {
		return err
	}
	same := true
	for _, name := range names {
		want, err := os.ReadFile(filepath.Join(e.reference(), name))
		if err != nil {
			return err
		}
		got, err := os.ReadFile(filepath.Join(a.work.dir(e), name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		lines := diffLines(string(got), string(want))
		if len(lines) == 0 {
			continue
		}
		same = false
		a.printf("%s\n", a.style.bold(name+"   - yours   + reference"))
		for _, line := range lines {
			switch line[0] {
			case '-':
				line = a.style.red(line)
			case '+':
				line = a.style.green(line)
			}
			a.printf("%s\n", line)
		}
	}
	if same {
		a.printf("Your code is the same as the reference.\n")
		return nil
	}
	a.printf("%s\n", a.style.dim("The reference is one correct answer. Yours can differ and still be right: the rules decide."))
	return nil
}

func (a *App) solution(e *Exercise) error {
	saved, err := a.work.solve(e)
	if err != nil {
		return err
	}
	if !a.state.done(e) {
		a.state.Filled[e.ID()] = true
	}
	if err := a.work.save(a.state); err != nil {
		return err
	}
	a.printf("The reference is in place. Your version was saved in %s\nRead it, close it, then `reset` and write it yourself.\n", a.rel(saved))
	return nil
}

func (a *App) reset(e *Exercise) error {
	saved, err := a.work.reset(e)
	if err != nil {
		return err
	}
	delete(a.state.Filled, e.ID())
	if err := a.work.save(a.state); err != nil {
		return err
	}
	a.printf("%s is back to its starting point. Your version was saved in %s\n", e.ID(), a.rel(saved))
	return nil
}
