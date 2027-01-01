package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Zed's extensions can add languages, themes and tools for its agent, but no
// panels. Its tasks can do what we need: they start dojo in Zed's own terminal,
// from a menu.

const zedMark = "// Written by dojo. Delete this line, and dojo leaves the file alone."

type zedTask struct {
	Label       string            `json:"label"`
	Command     string            `json:"command"`
	Args        []string          `json:"args"`
	Env         map[string]string `json:"env,omitempty"`
	Reveal      string            `json:"reveal"`
	Hide        string            `json:"hide"`
	Save        string            `json:"save"`
	ShowSummary bool              `json:"show_summary"`
	ShowCommand bool              `json:"show_command"`
}

func usesZed() bool {
	cmd, _ := editorCommand()
	return os.Getenv("ZED_TERM") != "" || len(cmd) > 0 && (filepath.Base(cmd[0]) == "zed" || strings.Contains(cmd[0], "Zed.app"))
}

// writeZedTasks puts dojo in the task menu of the workspace. It never touches a
// file that the reader wrote or took over.
func (a *App) writeZedTasks() error {
	file := filepath.Join(a.work.Root, ".zed", "tasks.json")
	old, err := os.ReadFile(file)
	if err == nil && !strings.HasPrefix(string(old), zedMark) {
		return nil
	}
	text, err := zedTasks(a.selfArgs())
	if err != nil || text == string(old) {
		return err
	}
	return writeFile(file, []byte(text))
}

func zedTasks(self []string) (string, error) {
	env := map[string]string{}
	for _, name := range []string{"DOJO_BIBLE", "DOJO_WORK", "DOJO_SITE", "DOJO_AGENT"} {
		if value := os.Getenv(name); value != "" {
			env[name] = value
		}
	}
	task := func(label, reveal, hide string, args ...string) zedTask {
		return zedTask{
			Label: "dojo: " + label, Command: self[0], Args: append(append([]string{}, self[1:]...), args...),
			Env: env, Reveal: reveal, Hide: hide, Save: "all",
		}
	}
	tasks, err := json.MarshalIndent([]zedTask{
		task("practise, with checks on every save", "always", "never", "watch"),
		task("open the lesson in the browser", "no_focus", "on_success", "lesson"),
		task("start the book", "no_focus", "never", "book"),
		task("work on it with an AI", "always", "never", "pair"),
	}, "", "  ")
	return zedMark + "\n" + string(tasks) + "\n", err
}

// selfArgs starts this program again. `go run` builds it into a folder that
// disappears, so then the source is started instead.
func (a *App) selfArgs() []string {
	exe, err := os.Executable()
	if err != nil || strings.Contains(exe, "go-build") || strings.HasSuffix(exe, ".test") {
		return []string{"go", "run", "-C", filepath.Join(a.catalog.BibleRoot, "tools", "dojo"), "."}
	}
	return []string{exe}
}
