package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// goTestSaved runs the same tests as goTest and gives the same answer. Only
// verify uses it, because verify tests a growing project again and again.
//
// `go test` makes every test program anew, although most packages haven't
// changed since the last step, and macOS scans each new program for seconds
// before its first start. This keeps the programs in bins, where Go only
// replaces those that would come out different. Every test still runs.
func goTestSaved(ctx context.Context, dir, bins string, race bool, cpu string) (map[string]*Report, []string, error) {
	flags := []string{"./..."}
	if cpu != "" {
		flags = append([]string{"-cpu=" + cpu}, flags...)
	}
	if race {
		flags = append([]string{"-race"}, flags...)
		bins = filepath.Join(bins, "race")
	}
	goCommand := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		return cmd.Output()
	}

	type pkg struct {
		ImportPath, Dir           string
		TestGoFiles, XTestGoFiles []string
		program                   string
	}
	list, err := goCommand("list", "-json=ImportPath,Dir,TestGoFiles,XTestGoFiles", "./...")
	if err != nil {
		return goTest(ctx, dir, flags...) // it says what's wrong
	}
	var pkgs []*pkg
	for dec := json.NewDecoder(bytes.NewReader(list)); ; {
		p := &pkg{}
		if err := dec.Decode(p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, nil, err
		}
		if len(p.TestGoFiles)+len(p.XTestGoFiles) > 0 {
			pkgs = append(pkgs, p)
		}
	}

	// Go names a test program after the last part of its package, so packages
	// with the same last part need folders of their own.
	var folders [][]string
	seen := map[string]int{}
	for _, p := range pkgs {
		_, name, _ := cutLast(p.ImportPath, "/")
		n := seen[name]
		seen[name]++
		if n == len(folders) {
			folders = append(folders, nil)
		}
		folders[n] = append(folders[n], p.ImportPath)
		p.program = filepath.Join(bins, fmt.Sprint(n), name+".test")
		if runtime.GOOS == "windows" {
			p.program += ".exe"
		}
	}
	for n, paths := range folders {
		folder := filepath.Join(bins, fmt.Sprint(n))
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return nil, nil, err
		}
		args := []string{"test", "-c", "-o", folder + string(filepath.Separator)}
		if race {
			args = append(args, "-race")
		}
		if _, err := goCommand(append(args, paths...)...); err != nil {
			return goTest(ctx, dir, flags...) // it doesn't compile, and goTest reports that
		}
	}

	// `go test` puts its own tools first in PATH, so do the same.
	root, err := goCommand("env", "GOROOT")
	if err != nil {
		return nil, nil, err
	}
	path := filepath.Join(strings.TrimSpace(string(root)), "bin") + string(filepath.ListSeparator) + os.Getenv("PATH")

	outputs := make([][]byte, len(pkgs))
	errs := make([]error, len(pkgs))
	var wg sync.WaitGroup
	slots := make(chan struct{}, runtime.GOMAXPROCS(0)) // as many at once as go test
	for i, p := range pkgs {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			args := []string{"tool", "test2json", "-p", p.ImportPath, p.program,
				"-test.v=test2json", "-test.paniconexit0", "-test.timeout=10m0s", "-test.count=1"}
			if cpu != "" {
				args = append(args, "-test.cpu="+cpu)
			}
			cmd := exec.CommandContext(ctx, "go", args...)
			cmd.Dir = p.Dir
			cmd.WaitDelay = 30 * time.Second // a server that a test left behind mustn't hold us up for ever
			cmd.Env = append(os.Environ(), "GOWORK=off", "PATH="+path, "PWD="+p.Dir)
			out, err := cmd.Output()
			if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
				errs[i] = err
			}
			outputs[i] = out
		})
	}
	wg.Wait()
	if err := errors.Join(append(errs, ctx.Err())...); err != nil {
		return nil, nil, err
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, nil, err
	}
	reports, order, err := parse(bytes.NewReader(slices.Concat(outputs...)), realDir)
	if err == nil && len(order) != len(pkgs) {
		err = fmt.Errorf("%d of %d test programs said nothing", len(pkgs)-len(order), len(pkgs))
	}
	return reports, order, err
}

// cutLast cuts s around the last sep. Without one, all of s comes after it.
func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return "", s, false
}
