// Graph counts who knows whom, in three versions of the program: as chapter 11 left it,
// as it is now, and as somebody in a hurry could have written it.
//
// It asks "go list" for the imports. So it's also a check of internal/contextmap, which
// reads the source itself.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"meridian/internal/contextmap"
)

func main() {
	versions := []struct{ name, dir string }{{"after chapter 11", os.Args[1]}, {"after chapter 12", os.Args[2]}, {"in a hurry", os.Args[3]}}
	fmt.Printf("%-18s %8s %6s %7s %9s %7s %8s %7s\n", "", "packages", "parts", "arrows", "compiler", "map: no", "tables", "circles")
	type version struct {
		name, dir    string
		pairs        []string
		bad, strange []string
	}
	var all []version
	for _, v := range versions {
		packages, pairs := graph(v.dir)
		parts := map[string]bool{}
		for _, p := range packages {
			if p := part(p); !strings.HasPrefix(p, "cmd/") {
				parts[p] = true
			}
		}
		says := "is happy"
		if out, err := command(v.dir, "go", "build", "./internal/...", "./cmd/...", "./api/..."); err != nil {
			says = "refuses"
			fmt.Println(string(out))
		}
		bad, err := contextmap.Forbidden(os.DirFS(v.dir), contextmap.Uses)
		check(err)
		strange, err := contextmap.Strangers(os.DirFS(v.dir), contextmap.Shared)
		check(err)
		fmt.Printf("%-18s %8d %6d %7d %9s %7d %8d %7d\n", v.name, len(packages), len(parts), len(pairs), says, len(bad), len(strange), circles(pairs))
		all = append(all, version{v.name, v.dir, pairs, bad, strange})
	}
	fmt.Print(`
packages: our own, without the programs in cmd/ and without tests
parts:    the first folder below internal/, and api/
arrows:   how many pairs of parts there are, where one imports the other
map: no:  imports that contextmap.Forbidden complains about
tables:   places where contextmap.Strangers finds somebody else's table
circles:  pairs of parts that need each other, directly or through others
`)
	for _, v := range all {
		fmt.Printf("\n%s:\n", v.name)
		for _, p := range v.pairs {
			fmt.Println("  " + p)
		}
	}
	for _, v := range all {
		for _, b := range slices.Concat(v.bad, v.strange) {
			first, _, _ := strings.Cut(b, "\n")
			fmt.Printf("\n%s: %s", v.name, first)
		}
	}

	fmt.Print("\n\nWhat comes along with a shared package, in the version in a hurry:\n")
	for _, p := range []string{"money", "failure", "common"} {
		out, err := command(os.Args[3], "go", "list", "-deps", "./internal/"+p)
		check(err)
		lines := strings.Fields(string(out))
		others := 0
		for _, l := range lines {
			if strings.Contains(l, ".") && !strings.HasPrefix(l, "vendor/") {
				others++
			}
		}
		fmt.Printf("  internal/%-8s %4d packages, %d of them from other people\n", p, len(lines)-1, others)
	}

	fmt.Print("\nThe kinds of errors have moved:\n")
	moved(os.Args[1], os.Args[2])

	fmt.Print("\nHow long it takes to ask:\n")
	for _, t := range []struct {
		name string
		ask  func()
	}{
		{"contextmap.Forbidden and Strangers", func() {
			_, err := contextmap.Forbidden(os.DirFS(os.Args[2]), contextmap.Uses)
			_, err2 := contextmap.Strangers(os.DirFS(os.Args[2]), contextmap.Shared)
			check(errors.Join(err, err2))
		}},
		{"go list -json", func() { graph(os.Args[2]) }},
	} {
		var took []time.Duration
		for range 5 {
			begin := time.Now()
			t.ask()
			took = append(took, time.Since(begin))
		}
		slices.Sort(took)
		fmt.Printf("  %-36s %6.1f ms (%.1f to %.1f, 5 runs)\n", t.name, ms(took[2]), ms(took[0]), ms(took[4]))
	}
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// graph returns our packages, and the arrows between parts.
func graph(dir string) (packages, pairs []string) {
	out, err := command(dir, "go", "list", "-json=ImportPath,Imports", "./internal/...", "./api/...")
	check(err)
	for d := json.NewDecoder(bytes.NewReader(out)); ; {
		var p struct {
			ImportPath string
			Imports    []string
		}
		if err := d.Decode(&p); err == io.EOF {
			break
		} else {
			check(err)
		}
		packages = append(packages, p.ImportPath)
		for _, i := range p.Imports {
			if strings.HasPrefix(i, "meridian/") && part(i) != part(p.ImportPath) {
				pairs = append(pairs, part(p.ImportPath)+" -> "+part(i))
			}
		}
	}
	slices.Sort(pairs)
	return packages, slices.Compact(pairs)
}

func part(pkg string) string {
	pkg = strings.TrimPrefix(strings.TrimPrefix(pkg, "meridian/"), "internal/")
	if strings.HasPrefix(pkg, "cmd/") {
		return pkg
	}
	first, _, _ := strings.Cut(pkg, "/")
	return first
}

// circles counts the pairs of parts that can reach each other.
func circles(pairs []string) (n int) {
	next := map[string][]string{}
	for _, p := range pairs {
		from, to, _ := strings.Cut(p, " -> ")
		next[from] = append(next[from], to)
	}
	var reach func(from, to string, seen map[string]bool) bool
	reach = func(from, to string, seen map[string]bool) bool {
		for _, n := range next[from] {
			if n == to {
				return true
			}
			if !seen[n] {
				seen[n] = true
				if reach(n, to, seen) {
					return true
				}
			}
		}
		return false
	}
	for a := range next {
		for b := range next {
			if a < b && reach(a, b, map[string]bool{}) && reach(b, a, map[string]bool{}) {
				n++
			}
		}
	}
	return n
}

var (
	outside = regexp.MustCompile(`\bdisputes\.(Error|Kind\w*|FieldError)\b`)
	inside  = regexp.MustCompile(`[^.\w](Error\{|Kind(Invalid|NotFound|Forbidden|Refused|Conflict|Broken|Of)?\b|FieldError\b)`)
)

// moved counts the places that use the names that went to internal/failure, and the files
// that had to change because of it.
func moved(before, after string) {
	files, uses, changed := 0, 0, []string{}
	check(filepath.WalkDir(before, func(name string, d os.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(name, ".go") {
			return err
		}
		text, err := os.ReadFile(name)
		check(err)
		rel, err := filepath.Rel(before, name)
		check(err)
		found := len(outside.FindAll(text, -1))
		if filepath.Dir(rel) == "internal/disputes" && filepath.Base(rel) != "errors.go" {
			found += len(inside.FindAll(text, -1))
		}
		if found > 0 {
			files, uses = files+1, uses+found
			now, err := os.ReadFile(filepath.Join(after, rel))
			check(err)
			if len(outside.FindAll(now, -1))+len(inside.FindAll(now, -1)) != len(outside.FindAll(text, -1))+len(inside.FindAll(text, -1)) {
				changed = append(changed, rel)
			}
		}
		return nil
	}))
	fmt.Printf("  %d files use them in %d places. With the aliases in disputes/errors.go, %d of these files had to change: %s\n", files, uses, len(changed), strings.Join(changed, ", "))
}

func command(dir, program string, args ...string) ([]byte, error) {
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	var complaint bytes.Buffer
	cmd.Stderr = &complaint
	out, err := cmd.Output()
	if err != nil {
		return complaint.Bytes(), fmt.Errorf("%s in %s: %w\n%s", strings.Join(cmd.Args, " "), dir, err, complaint.String())
	}
	return out, nil
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
