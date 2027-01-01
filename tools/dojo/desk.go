package main

import (
	"cmp"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// The reader has three things open: the book in a browser, the exercise in an
// editor, and dojo in a terminal. This file connects them.

const usualSite = "http://localhost:3000"

// Another project may already use port 3000. `pnpm dev` then takes the next one.
var sitePorts = []string{"3000", "3001", "3002", "3003", "3004", "3005"}

// site is the address of the book. It asks every port at once and only believes
// a page that says it's this book.
func (a *App) site() string {
	if env := strings.TrimRight(os.Getenv("DOJO_SITE"), "/"); env != "" {
		return env
	}
	if a.siteURL == "" {
		a.siteURL = findSite(sitePorts)
	}
	return cmp.Or(a.siteURL, usualSite)
}

func findSite(ports []string) string {
	client := http.Client{Timeout: 700 * time.Millisecond}
	found := make([]string, len(ports))
	var wg sync.WaitGroup
	for i, port := range ports {
		wg.Go(func() {
			url := "http://localhost:" + port
			res, err := client.Get(url + "/manifest.webmanifest")
			if err != nil {
				return
			}
			defer res.Body.Close()
			body, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
			if res.StatusCode == http.StatusOK && strings.Contains(string(body), "Go Bible") {
				found[i] = url
			}
		})
	}
	wg.Wait()
	return cmp.Or(found...)
}

// openLesson says whether the page could be opened.
func (a *App) openLesson(e *Exercise) bool {
	if os.Getenv("DOJO_SITE") == "" {
		a.siteURL = findSite(sitePorts) // it may have been started a moment ago
		if a.siteURL == "" {
			a.printf("\n%s\n\n  dojo book\n\n%s\n",
				a.p.bold("The book isn't running on this computer. Start it in a second terminal and leave it open:"),
				a.p.dim("Then press l again."))
			return false
		}
	}
	url := a.site() + e.Lesson
	if err := openURL(url); err != nil {
		a.printf("Open in your browser: %s\n", a.p.cyan(url))
		return true
	}
	a.printf("Opened %s\n", a.p.cyan(url))
	return true
}

// freePort is the first port that no other program uses.
func freePort(ports []string) string {
	for _, port := range ports {
		conn, err := net.DialTimeout("tcp", "localhost:"+port, 300*time.Millisecond)
		if err != nil {
			return port
		}
		conn.Close()
	}
	return ports[0]
}

func openURL(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

// editorCommand is the reader's choice, or else an editor that is installed.
// The last result says whether it takes a folder next to the file.
func editorCommand() (cmd []string, folders bool) {
	if env := cmp.Or(os.Getenv("DOJO_EDITOR"), os.Getenv("VISUAL"), os.Getenv("EDITOR")); env != "" {
		words := strings.Fields(env)
		base := filepath.Base(words[0])
		return words, base == "zed" || base == "code" || base == "cursor"
	}
	for _, name := range []string{"zed", "/Applications/Zed.app/Contents/MacOS/cli", "code", "cursor"} {
		if path, err := exec.LookPath(name); err == nil {
			return []string{path}, true
		}
	}
	if runtime.GOOS == "darwin" {
		return []string{"open", "-t"}, false
	}
	return nil, false
}

// openInEditor opens the workspace with the file of the exercise in it. The
// folder matters: with it, the editor can jump to definitions, and its terminal
// starts in the right place.
func (a *App) openInEditor(e *Exercise) {
	if len(e.Edit) == 0 {
		return
	}
	target := filepath.Join(a.work.dir(e), filepath.FromSlash(e.Edit[0]))
	cmd, folders := editorCommand()
	if len(cmd) > 0 {
		if usesZed() {
			if err := a.writeZedTasks(); err != nil {
				a.printf("%s\n", a.p.dim("Zed's task menu couldn't be written: "+err.Error()))
			}
		}
		args := cmd[1:]
		// In a terminal inside the editor, the folder is open already.
		inside := os.Getenv("ZED_TERM") != "" || os.Getenv("TERM_PROGRAM") == "vscode"
		if folders && !inside {
			args = append(args, a.work.Root)
		}
		if err := exec.Command(cmd[0], append(args, target)...).Start(); err == nil {
			a.printf("Opened %s\n", a.p.bold(a.relPath(target)))
			return
		}
	}
	a.printf("Open in your editor: %s\n", a.p.bold(target))
}

// watch runs the checks after every save, until the reader presses a key. It
// returns that key for the session to act on.
func (a *App) watch(ctx context.Context, e *Exercise) (keyEvent, bool, error) {
	restore, err := enableRawMode(a.inFile)
	if err != nil {
		return keyQuit, false, err
	}
	defer restore()

	type press struct {
		key keyEvent
		err error
	}
	pressed := make(chan press, 1)
	go func() {
		key, _, err := readRawKey(a.inFile)
		pressed <- press{key, err}
	}()

	passed := false
	last := a.savedAt(e)
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	a.printf("\n%s", a.p.cyan("Watching. Save your file and the checks run. The keys work as usual, ? lists them, and w stops watching."))
	for {
		select {
		case <-ctx.Done():
			return keyQuit, passed, nil
		case p := <-pressed:
			return p.key, passed, p.err
		case <-tick.C:
			now := a.savedAt(e)
			if now == last {
				continue
			}
			last = now
			a.printf("\n")
			if passed, err = a.runCheck(ctx, e, false); err != nil {
				return keyQuit, false, err
			}
			if passed {
				a.printf("\n%s", a.p.dim("Press ")+a.p.bold("ENTER")+a.p.dim(" for the next exercise, or any other key"))
			} else {
				a.printf("\n%s", a.p.cyan("Watching for your next save."))
			}
		}
	}
}

// savedAt changes whenever one of the reader's Go files changes.
func (a *App) savedAt(e *Exercise) string {
	dir := a.work.dir(e)
	names, err := listFiles(dir)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, name := range names {
		if filepath.Ext(name) != ".go" && filepath.Ext(name) != ".sql" {
			continue
		}
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil {
			b.WriteString(name + info.ModTime().String())
		}
	}
	return b.String()
}
