// Layers measures how long each layer of tests takes. It compiles the test programs
// first, so the times are those of the tests alone.
package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"meridian/measure/internal/layer"
)

const runs = 7

func main() {
	log.SetFlags(0)
	bin, err := os.MkdirTemp("", "layers-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(bin)

	fmt.Printf("%d runs of each, after one that doesn't count; the median and the range\n\n", runs)
	fmt.Printf("%-28s %5s   %s\n", "layer", "tests", "time")
	for _, l := range layer.All {
		tests := count(l)
		show(l.Name, tests, measure(bin, l))
		if l.Name == "component" {
			show("component, one at a time", tests, measure(bin, l, "-test.parallel=1"))
		}
	}
}

func show(name string, tests int, took []time.Duration) {
	slices.Sort(took)
	ms := func(d time.Duration) string { return fmt.Sprintf("%.2f s", d.Seconds()) }
	fmt.Printf("%-28s %5d   %s (%s to %s)\n", name, tests, ms(took[len(took)/2]), ms(took[0]), ms(took[len(took)-1]))
}

// count runs the layer once with go test, and returns how many tests it has.
func count(l layer.Layer) int {
	r, err := l.Test(".")
	if err != nil || len(r.Failed) > 0 {
		log.Fatalf("%s: %v %q", l.Name, err, r.Failed)
	}
	return r.Passed
}

// measure runs the test programs of a layer one after the other, and returns how
// long all of them took together, for each run.
func measure(bin string, l layer.Layer, flags ...string) []time.Duration {
	var programs []*exec.Cmd
	for _, p := range l.Packages {
		file := filepath.Join(bin, strings.ReplaceAll(p, "/", "_")+".test")
		if out, err := exec.Command("go", "test", "-c", "-o", file, p).CombinedOutput(); err != nil {
			log.Fatalf("%s: %v\n%s", p, err, out)
		}
		args := flags
		if l.Run != "" {
			args = append([]string{"-test.run=" + l.Run}, flags...)
		}
		cmd := exec.Command(file, args...)
		cmd.Dir = p // where go test runs it too
		programs = append(programs, cmd)
	}
	var took []time.Duration
	for i := range runs + 1 {
		start := time.Now()
		for _, p := range programs {
			cmd := *p
			var said bytes.Buffer
			cmd.Stdout, cmd.Stderr = &said, &said
			if err := cmd.Run(); err != nil {
				log.Fatalf("%s: %v\n%s", cmd.Path, err, &said)
			}
		}
		if i > 0 { // the first start of a new program takes longer
			took = append(took, time.Since(start))
		}
	}
	return took
}
