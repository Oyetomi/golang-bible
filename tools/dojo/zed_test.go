package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestZedTasksStartDojoAndSpareTheReadersFile(t *testing.T) {
	app, _, _ := testApp(t, "basics/01-welcome")
	file := filepath.Join(app.work.Root, ".zed", "tasks.json")
	if err := app.writeZedTasks(); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(text), "\n") // the first line is a comment, which Zed allows
	var tasks []zedTask
	if err := json.Unmarshal([]byte(list), &tasks); err != nil {
		t.Fatal(err)
	}
	var started []string
	for _, task := range tasks {
		if task.Command == "" || task.Save != "all" {
			t.Errorf("%s: command %q, save %q", task.Label, task.Command, task.Save)
		}
		started = append(started, task.Args[len(task.Args)-1])
	}
	if got := strings.Join(started, " "); got != "watch lesson book pair" {
		t.Errorf("the tasks start %q", got)
	}

	own := `[{"label": "mine", "command": "true"}]`
	if err := os.WriteFile(file, []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.writeZedTasks(); err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(file); string(text) != own {
		t.Errorf("the reader's own file was replaced by %q", text)
	}
}

func TestBookIsOldAfterAChange(t *testing.T) {
	root := t.TempDir()
	page, build := filepath.Join(root, "content", "part-1", "01.mdx"), filepath.Join(root, ".next", "BUILD_ID")
	if err := writeFile(page, nil); err != nil {
		t.Fatal(err)
	}
	if !bookIsOld(root) {
		t.Error("a book that was never built has to be built")
	}
	if err := writeFile(build, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, step := range []struct {
		changed time.Time
		old     bool
	}{{now.Add(-time.Hour), false}, {now.Add(time.Hour), true}} {
		if err := os.Chtimes(page, step.changed, step.changed); err != nil {
			t.Fatal(err)
		}
		if got := bookIsOld(root); got != step.old {
			t.Errorf("page changed at %s: bookIsOld = %t, want %t", step.changed.Format(time.Kitchen), got, step.old)
		}
	}
}
