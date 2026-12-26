package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRealCommand(t *testing.T) {
	// home makes a real folder called home, with 2500 bytes of video and 500 of
	// notes, and moves the test next to it.
	home := func(t *testing.T) {
		t.Helper()
		t.Chdir(t.TempDir())
		for name, size := range map[string]int{"home/videos/party.mp4": 2500, "home/notes.txt": 500} {
			if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, make([]byte, size), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// lineWith finds the first line that has all the words, or -1.
	lineWith := func(text string, words ...string) int {
		for i, line := range strings.Split(text, "\n") {
			found := 0
			for _, w := range words {
				if strings.Contains(line, w) {
					found++
				}
			}
			if found == len(words) {
				return i
			}
		}
		return -1
	}
	// call runs the command inside this test and checks what it returns.
	call := func(t *testing.T, want int, args ...string) (stdout, stderr string) {
		t.Helper()
		if want == 2 {
			t.Logf("calling run(%q). If nothing follows this line, run ended the program instead of returning a number", args)
		}
		var out, errs bytes.Buffer
		if got := run(args, &out, &errs); got != want {
			t.Fatalf("run(%q) returned %d, want %d\nstdout: %s\nstderr: %s", args, got, want, &out, &errs)
		}
		return out.String(), errs.String()
	}

	t.Run("every file is on stdout with its size, largest first", func(t *testing.T) {
		home(t)
		out, _ := call(t, 0, "home")
		video, notes := lineWith(out, "2.5 KB", "videos/party.mp4"), lineWith(out, "500 B", "notes.txt")
		if video < 0 || notes < video {
			t.Errorf("want a line with 2.5 KB and videos/party.mp4, then one with 500 B and notes.txt. The stdout given to run got:\n%s", out)
		}
	})
	t.Run("the total is on stdout after the files", func(t *testing.T) {
		home(t)
		out, _ := call(t, 0, "home")
		if lineWith(out, "3.0 KB", "total") <= lineWith(out, "notes.txt") {
			t.Errorf("want a last line with 3.0 KB and the word total. The stdout given to run got:\n%s", out)
		}
	})
	t.Run("-n sets how many files are listed", func(t *testing.T) {
		home(t)
		out, _ := call(t, 0, "-n", "1", "home")
		if lineWith(out, "party.mp4") < 0 || lineWith(out, "notes.txt") >= 0 || lineWith(out, "3.0 KB", "total") < 0 {
			t.Errorf("with -n 1, want only party.mp4 and the total of all files, 3.0 KB. The stdout given to run got:\n%s", out)
		}
	})
	t.Run("without a folder it measures the current one", func(t *testing.T) {
		home(t)
		t.Chdir("home")
		if out, _ := call(t, 0); lineWith(out, "2.5 KB", "party.mp4") < 0 {
			t.Errorf("want a line with 2.5 KB and party.mp4. The stdout given to run got:\n%s", out)
		}
	})
	t.Run("a skipped folder is named on stderr, and the code is still 0", func(t *testing.T) {
		home(t)
		if err := os.Mkdir("home/private", 0o000); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadDir("home/private"); err == nil {
			t.Skip("this user can open every folder, so there is nothing to skip")
		}
		out, errs := call(t, 0, "home")
		if lineWith(errs, "private") < 0 || lineWith(out, "private") >= 0 {
			t.Errorf("home/private is locked, want a line about it on the stderr given to run, and not on stdout\nstdout: %s\nstderr: %s", out, errs)
		}
	})
	for _, c := range []struct {
		name string
		code int
		args []string
	}{
		{"a folder that can't be read gives code 1", 1, []string{"no-such-folder"}},
		{"an unknown flag gives code 2", 2, []string{"-size", "3"}},
		{"an -n below zero gives code 2", 2, []string{"-n", "-1"}},
		{"a flag after the folder gives code 2 and is not ignored", 2, []string{"home", "-n", "3"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			home(t)
			if out, errs := call(t, c.code, c.args...); out != "" || errs == "" {
				t.Errorf("run(%q): want a message on the stderr given to run, and nothing on stdout\nstdout: %s\nstderr: %s", c.args, out, errs)
			}
		})
	}

	t.Run("the real program prints the files and ends with your exit code", func(t *testing.T) {
		program := filepath.Join(t.TempDir(), "diskusage.exe") // Windows needs the .exe, others don't mind
		if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", program, ".").CombinedOutput(); err != nil {
			t.Fatalf("go build failed: %v\n%s", err, out)
		}
		home(t)
		start := func(args ...string) (stdout string, code int) {
			cmd := exec.CommandContext(t.Context(), program, args...)
			out, err := cmd.Output()
			if cmd.ProcessState == nil {
				t.Fatalf("the program didn't start: %v", err)
			}
			return string(out), cmd.ProcessState.ExitCode()
		}
		if out, code := start("home"); code != 0 || lineWith(out, "2.5 KB", "party.mp4") < 0 {
			t.Errorf("diskusage home ended with %d, want 0 and a line with 2.5 KB and party.mp4. Does main.go call run? stdout was:\n%s", code, out)
		}
		if _, code := start("-size", "3"); code != 2 {
			t.Errorf("diskusage -size 3 ended with %d, want 2. Does main.go give the number from run to os.Exit?", code)
		}
	})
}
