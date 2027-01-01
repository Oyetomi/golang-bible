package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// serveBook starts the book together with the page where exercises are solved,
// opens it in the browser, and keeps it running until the reader presses Ctrl+C.
// With dev, changes to the book show up at once.
func (a *App) serveBook(ctx context.Context, dev bool) error {
	page := "/" // it knows what to read next, and the exercises are in the chapters
	root := a.catalog.BibleRoot
	if site := findDesk(sitePorts, root); site != "" {
		a.printf("The book is running already: %s\n", a.p.cyan(site+page))
		return openURL(site + page)
	}
	if _, err := exec.LookPath("pnpm"); err != nil {
		return errors.New("the book needs Node.js and pnpm: https://pnpm.io/installation")
	}
	if !exists(filepath.Join(root, "node_modules")) {
		a.printf("Installing what the book needs. This happens once.\n")
		if err := a.pnpm(ctx, root, "install"); err != nil {
			return err
		}
	}
	if !dev && bookIsOld(root) {
		a.printf("Building the book. This takes a few minutes, and only happens when it has changed.\n")
		if err := a.pnpm(ctx, root, "build"); err != nil {
			return err
		}
	}

	port := freePort(sitePorts)
	go func() {
		for ctx.Err() == nil {
			if site := findSite([]string{port}); site != "" {
				a.printf("\n%s %s\n%s\n", a.p.bold("The book is open:"), a.p.cyan(site+page), a.p.dim("Leave this running while you read. Ctrl+C stops it."))
				_ = openURL(site + page)
				return
			}
			time.Sleep(300 * time.Millisecond)
		}
	}()

	// The book runs behind dojo, on a port that nobody needs to know.
	inside, err := hiddenPort()
	if err != nil {
		return err
	}
	desk, err := a.newDesk("http://127.0.0.1:" + inside)
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	go func() { stop(desk.serve(ctx, "127.0.0.1:"+port)) }()
	script := "serve"
	if dev {
		script = "dev:site"
	}
	// Exercises don't work at the inner address, so nobody should see it.
	quiet := *a
	quiet.out = &lineFilter{to: a.out, drop: ":" + inside}
	if err := quiet.pnpm(ctx, root, "--silent", script, "-H", "127.0.0.1", "-p", inside); err != nil {
		return err
	}
	if err := context.Cause(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

func (a *App) pnpm(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "pnpm", args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, a.out, os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil // the reader stopped it
	}
	return err
}

// lineFilter passes on whole lines, except those that contain drop.
type lineFilter struct {
	to   io.Writer
	drop string
	rest []byte
}

func (f *lineFilter) Write(p []byte) (int, error) {
	f.rest = append(f.rest, p...)
	for {
		line, rest, ok := bytes.Cut(f.rest, []byte("\n"))
		if !ok {
			return len(p), nil
		}
		if !bytes.Contains(line, []byte(f.drop)) {
			if _, err := fmt.Fprintf(f.to, "%s\n", line); err != nil {
				return 0, err
			}
		}
		f.rest = rest
	}
}

// bookIsOld says whether a page or a part of the site is newer than the build.
func bookIsOld(root string) bool {
	built, err := os.Stat(filepath.Join(root, ".next", "BUILD_ID"))
	if err != nil {
		return true
	}
	old := false
	for _, dir := range []string{"content", "app", "components", "lib"} {
		_ = filepath.WalkDir(filepath.Join(root, dir), func(_ string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if info, err := d.Info(); err == nil && info.ModTime().After(built.ModTime()) {
				old = true
				return filepath.SkipAll
			}
			return nil
		})
	}
	return old
}
