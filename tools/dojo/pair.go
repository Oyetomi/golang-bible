package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// An agent is a coding assistant that runs in the terminal. args come before
// the first message.
type agent struct {
	name string
	bin  string
	args []string
}

var knownAgents = []agent{
	{"Claude Code", "claude", nil},
	{"Codex", "codex", nil},
	{"Antigravity", "agy", []string{"-i"}},
	{"Gemini CLI", "gemini", []string{"-i"}},
}

const (
	pairMark    = "<!-- Written by dojo. It changes with every exercise. -->"
	pairMessage = "Read AGENTS.md in this folder. Be my pair for this exercise, and start with your first question."

	// pairEnv is set for the assistant and for every command it runs.
	pairEnv = "DOJO_PAIR"
)

// Most assistants read AGENTS.md by themselves. The other two names lead there.
var pairFiles = []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"}

const pairRules = `# You are the reader's pair

The reader is learning Go with this exercise. It's worth nothing to them if you
solve it. Your job is to make them decide, and to tell them what each decision
costs.

## How to work

1. Ask what this exercise needs, in the reader's own words. Don't summarise the
   task for them. If they miss a rule, ask about a case that breaks it.
2. Ask who types: the reader, or you.
3. Find the decisions in this exercise: where a rule lives, which type carries
   it, who may change the data, what happens on failure. Take one at a time.
   Show two ways that could both work, and what each one costs. A sketch for
   each is at most four lines: enough to see the difference, never a function
   that the reader could paste in. Then stop and wait for an answer with a
   reason.
4. Don't say which way you prefer before they have chosen. If the reason doesn't
   hold, say what would go wrong. If it does, go with it, even if you would have
   chosen differently.
5. Write only what was decided, in small pieces, and only in the files listed
   under "Files to edit".
6. Run the checks. Read the first ✗ line together, and ask what they think the
   cause is before you name it.
7. When every check passes, ask the closing question at the end of this file.
   Talk about the answer. Then they go back to dojo for the next exercise.

Keep each message short, and ask one question at a time. Use the words of the
exercise for the things in it.

## What you never do

- Open or search for a solution. That covers every ` + "`reference`" + ` and
  ` + "`solutions`" + ` folder of the book, and the solutions inside its chapters.
- Change a test, or a file that isn't listed below.
- Write the whole exercise at once, even when the reader asks for it. Tell them
  that ` + "`s`" + ` in dojo puts the solution in place and saves their version first.
`

// pairBrief is what the assistant reads: the rules, then this exercise.
func (a *App) pairBrief(e *Exercise) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n%s\n# The exercise: %s\n\n%s\n", pairMark, pairRules, e.Title, e.Task)
	if e.Example != "" {
		fmt.Fprintf(&b, "\nExample: %s\n", e.Example)
	}
	b.WriteString("\n## Files to edit\n\n")
	for _, name := range e.Edit {
		full := filepath.Join(a.work.dir(e), filepath.FromSlash(name))
		if rel, err := filepath.Rel(a.work.moduleDir(e), full); err == nil {
			full = filepath.ToSlash(rel)
		}
		fmt.Fprintf(&b, "- `%s`\n", full)
	}
	fmt.Fprintf(&b, "\n## Run the checks\n\n```sh\n%s run\n```\n", a.selfCommand())
	if lesson := a.lessonFile(e); lesson != "" {
		b.WriteString("\n## The theory\n\nThe reader has this chapter. Send them back to it when an idea is missing,\nand use its words.\n\n")
		fmt.Fprintf(&b, "- File: `%s`\n", lesson)
		if _, section, ok := strings.Cut(e.Lesson, "#"); ok {
			fmt.Fprintf(&b, "- Section: %s\n", strings.ReplaceAll(section, "-", " "))
		}
	}
	if len(e.Hints) > 0 {
		b.WriteString("\n## Hints\n\nOnly when the reader is stuck. One at a time, in this order.\n\n")
		for i, hint := range e.Hints {
			fmt.Fprintf(&b, "%d. %s\n", i+1, strings.ReplaceAll(hint, "\n", " "))
		}
	}
	if e.Explain != "" {
		fmt.Fprintf(&b, "\n## The closing question\n\n%s\n", e.Explain)
	}
	return b.String()
}

// lessonFile finds the chapter of an exercise in the book.
func (a *App) lessonFile(e *Exercise) string {
	page, _, _ := strings.Cut(strings.Trim(e.Lesson, "/"), "#")
	part, slug, ok := strings.Cut(page, "/")
	if !ok {
		return ""
	}
	found, err := filepath.Glob(filepath.Join(a.catalog.BibleRoot, "content", part, "[0-9]*-"+slug+".mdx"))
	if err != nil {
		return ""
	}
	for _, file := range found {
		number, rest, _ := strings.Cut(filepath.Base(file), "-")
		if _, err := strconv.Atoi(number); err == nil && rest == slug+".mdx" {
			return file
		}
	}
	return ""
}

// selfCommand is how the assistant starts dojo. The program that `go run` built
// is gone when dojo ends, so it isn't a command to write down.
func (a *App) selfCommand() string {
	exe, err := os.Executable()
	if err != nil || strings.Contains(exe, "go-build") || strings.HasSuffix(exe, ".test") {
		return fmt.Sprintf("go run -C %q .", filepath.Join(a.catalog.BibleRoot, "tools", "dojo"))
	}
	return fmt.Sprintf("%q", exe)
}

// writePairFiles puts the brief where assistants look for it. A file that the
// reader wrote stays as it is.
func (a *App) writePairFiles(e *Exercise) error {
	dir := a.work.moduleDir(e)
	for i, name := range pairFiles {
		path := filepath.Join(dir, name)
		if old, err := os.ReadFile(path); err == nil && !strings.HasPrefix(string(old), pairMark) {
			if i == 0 {
				return fmt.Errorf("%s is your own file, so dojo doesn't write over it; move it away to pair on this exercise", a.relPath(path))
			}
			continue
		}
		body := pairMark + "\n\n@AGENTS.md\n"
		if i == 0 {
			body = a.pairBrief(e)
		}
		if err := writeFile(path, []byte(body)); err != nil {
			return err
		}
	}
	return nil
}

func installedAgents() []agent {
	var found []agent
	for _, ag := range knownAgents {
		if _, err := exec.LookPath(ag.bin); err == nil {
			found = append(found, ag)
		}
	}
	return found
}

// chooseAgent takes the one that was asked for, then DOJO_AGENT, then the last
// one used. Otherwise the reader picks. No agent and no error means that none is
// installed, or that nobody can answer.
func (a *App) chooseAgent(want string) (*agent, error) {
	if want == "" {
		if words := strings.Fields(os.Getenv("DOJO_AGENT")); len(words) > 0 {
			return &agent{name: words[0], bin: words[0], args: words[1:]}, nil
		}
	}
	found := installedAgents()
	for _, name := range []string{want, a.state.Agent} {
		for _, ag := range found {
			if name != "" && strings.EqualFold(name, ag.bin) {
				return &ag, nil
			}
		}
		if want != "" {
			return nil, fmt.Errorf("%q isn't an assistant that dojo can start here; it knows claude, codex, agy and gemini, and DOJO_AGENT can name another command", want)
		}
	}
	if len(found) == 0 || !a.interactive {
		return nil, nil
	}
	if len(found) == 1 {
		return &found[0], nil
	}
	a.printf("\n%s\n", a.p.bold("Which assistant do you want to work with?"))
	for i, ag := range found {
		a.printf("  %s  %s\n", a.p.bold(strconv.Itoa(i+1)), ag.name)
	}
	a.printf("\n%s ", a.p.dim("Press its number, or any other key to go back"))
	_, tok, err := readKey(a.inFile, a.inBuf, a.interactive)
	a.printf("\n")
	if err != nil {
		return nil, err
	}
	if n, err := strconv.Atoi(tok); err == nil && n >= 1 && n <= len(found) {
		return &found[n-1], nil
	}
	return nil, errNoAgentPicked
}

var errNoAgentPicked = errors.New("no assistant picked")

// pair hands the terminal to the reader's own assistant, with rules that keep
// the decisions with the reader. It reports whether the exercise was solved.
func (a *App) pair(ctx context.Context, e *Exercise, want string) (bool, error) {
	if !exists(a.work.dir(e)) {
		if _, _, err := a.work.prepare(e); err != nil {
			return false, err
		}
	}
	filesOnly := want == "--files"
	var ag *agent
	if !filesOnly {
		var err error
		if ag, err = a.chooseAgent(want); errors.Is(err, errNoAgentPicked) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	if err := a.writePairFiles(e); err != nil {
		return false, err
	}
	a.state.Pairing = true
	if ag != nil {
		a.state.Agent = ag.bin
	}
	if err := a.work.saveState(a.state); err != nil {
		return false, err
	}

	dir := a.work.moduleDir(e)
	if ag == nil {
		a.printf("\n%s\n\n  %s  %s\n  %s  %s\n",
			a.p.bold("Your assistant can now be your pair. In your editor or terminal:"),
			a.p.dim("Open"), a.p.bold(a.relPath(dir)),
			a.p.dim("Send"), a.p.cyan(pairMessage))
		return false, nil
	}

	a.printf("\n%s %s\n%s\n\n", a.p.bold("Pairing with"), a.p.bold(ag.name),
		a.p.dim("It asks, and you decide. The exercise and your code go to the company behind it.\nLeave it as usual to come back to dojo."))
	solvedBefore := a.state.done(e)
	cmd := exec.Command(ag.bin, append(append([]string{}, ag.args...), pairMessage)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), pairEnv+"=1", "DOJO_BIBLE="+a.catalog.BibleRoot, "DOJO_WORK="+a.work.Root)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, a.out, os.Stderr
	runErr := cmd.Run()

	// The assistant ran the checks in a dojo of its own, which saved the result.
	st, err := a.work.loadState()
	if err != nil {
		return false, err
	}
	*a.state = *st
	if exitErr := (*exec.ExitError)(nil); runErr != nil && !errors.As(runErr, &exitErr) {
		return false, fmt.Errorf("could not start %s: %w", ag.name, runErr)
	}
	a.printf("\n%s\n", a.p.dim("Back in dojo."))
	return !solvedBefore && a.state.done(e), nil
}

// refuseInPair keeps the solution away from an assistant that runs dojo itself.
func refuseInPair(cmd string) error {
	if os.Getenv(pairEnv) == "" {
		return nil
	}
	switch cmd {
	case "solution", "sync", "diff", "reset", "next", "start", "auto", "go", "verify", "pair":
		return fmt.Errorf("`dojo %s` is for the reader. You're the pair: talk about the next decision instead", cmd)
	}
	return nil
}
