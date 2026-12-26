// Changes makes each change in a copy of the code and checks it. For every change
// it runs the change's test before (it has to fail) and after (it has to pass),
// and the shared test after. Then it counts the files that the change touched.
//
// For the layered version it also leaves out one file of each change at a time,
// to see whether anything would tell us that we forgot it.
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"measure/tree"
)

type change struct {
	name, patch, version string
	test                 string // what only the change can pass; empty when nothing should change
	forget               bool   // also try it with one file left out
}

var all = []change{
	{"add the field reason", "field-plain.patch", "plain", "TestAddField", false},
	{"add the field reason", "field-layered.patch", "layered", "TestAddField", true},
	{"make the title unique", "title-plain.patch", "plain", "TestUniqueTitle", false},
	{"make the title unique", "title-layered.patch", "layered", "TestUniqueTitle", true},
	{"take the service out", "service-layered.patch", "layered", "", false},
	{"approve a text", "approval-plain.patch", "plain", "TestApproval", false},
}

func main() {
	for _, c := range all {
		dir := copyOfModule()
		before := lines(filepath.Join(dir, c.version))
		if c.test != "" && test(dir, c.test, c.version) {
			log.Fatalf("%s: %s passes without the change", c.patch, c.test)
		}
		apply(dir, c.patch, "")
		if c.test != "" && !test(dir, c.test, c.version) {
			log.Fatalf("%s: %s fails with the change", c.patch, c.test)
		}
		if !test(dir, "TestSame", c.version) {
			log.Fatalf("%s: the shared test fails with the change", c.patch)
		}
		files := touched(dir)
		fmt.Printf("%s, %s: %d file(s), %d lines of code before, %d after\n",
			c.name, c.version, len(files), before, lines(filepath.Join(dir, c.version)))
		for _, f := range files {
			fmt.Printf("    %s\n", f)
		}
		remove(dir)
		if !c.forget {
			continue
		}
		for _, f := range files {
			dir := copyOfModule()
			apply(dir, c.patch, f)
			told := "it builds, and only a test notices"
			if exec.Command("go", "build", "-C", dir, "./...").Run() != nil {
				told = "it doesn't compile"
			} else if test(dir, c.test, c.version) {
				told = "it works without this file"
			}
			fmt.Printf("    forget %s: %s\n", f, told)
			remove(dir)
		}
	}
	fmt.Println("\nEvery change passes its own test and the shared test. The shared test was not edited.")
}

// copyOfModule copies this module into a new folder and returns its path.
func copyOfModule() string {
	dir, err := os.MkdirTemp("", "templates-")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.CopyFS(dir, os.DirFS(".")); err != nil {
		log.Fatal(err)
	}
	return dir
}

func remove(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		log.Fatal(err)
	}
}

// apply makes the change in dir. It leaves out the file called without.
func apply(dir, patch, without string) {
	args := []string{"-C", dir, "apply"}
	if without != "" {
		args = append(args, "--exclude="+without)
	}
	if out, err := exec.Command("git", append(args, filepath.Join("changes", patch))...).CombinedOutput(); err != nil {
		log.Fatalf("git apply %s: %v\n%s", patch, err, out)
	}
}

// test reports whether a test passes for one version.
func test(dir, name, version string) bool {
	return exec.Command("go", "test", "-C", dir, "-count=1", "-run", name+"/"+version, "./same").Run() == nil
}

// touched returns the files that differ from this module.
func touched(dir string) []string {
	out, _ := exec.Command("diff", "-rq", ".", dir).Output() // status 1 means that they differ
	var files []string
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		switch {
		case f[0] == "Files": // Files ./a.go and /tmp/x/a.go differ
			files = append(files, strings.TrimPrefix(f[1], "./"))
		case f[0] == "Only": // Only in ./layered: app
			files = append(files, strings.TrimPrefix(strings.TrimSuffix(f[2], ":")+"/"+f[3], "./")+" (gone)")
		}
	}
	return files
}

func lines(dir string) int {
	files, err := tree.Files(dir)
	if err != nil {
		log.Fatal(err)
	}
	n := 0
	for _, f := range files {
		k, err := tree.CodeLines(f)
		if err != nil {
			log.Fatal(err)
		}
		n += k
	}
	return n
}
