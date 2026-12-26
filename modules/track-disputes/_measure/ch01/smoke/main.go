// Smoke times the whole path through the real program: build it, start it, open
// a dispute, read it, send evidence, stop it. Next to that it times the unit
// tests of the rules alone.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"meridian/measure/program"
)

func main() {
	runs := flag.Int("runs", 20, "how often to repeat everything")
	flag.Parse()
	dir, err := os.MkdirTemp("", "disputes-smoke-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)

	rules := filepath.Join(dir, "rules.test")
	if out, err := exec.Command("go", "test", "-c", "-o", rules, "./internal/disputes").CombinedOutput(); err != nil {
		log.Fatalf("go test -c: %v\n%s", err, out)
	}
	list, err := exec.Command(rules, "-test.v").Output()
	if err != nil {
		log.Fatalf("the rules' unit tests fail: %v\n%s", err, list)
	}
	count := strings.Count(string(list), "    --- PASS")

	// The system checks a new program file the first time it runs. That isn't our
	// program's time, so the first start is shown apart.
	bin, err := program.Build(dir)
	if err != nil {
		log.Fatal(err)
	}
	began := time.Now()
	p, err := program.Start(bin)
	if err != nil {
		log.Fatal(err)
	}
	first := time.Since(began)
	if err := p.Stop(); err != nil {
		log.Fatal(err)
	}

	parts := []string{
		"start, until /healthz answers", "open a dispute", "read it", "send evidence", "stop, until the process is gone",
		"all five together", "go build, only linking left", fmt.Sprintf("the %d unit tests of the rules", count),
	}
	times := map[string][]time.Duration{}
	for range *runs {
		took := once(bin, rules, dir)
		for i, part := range parts {
			times[part] = append(times[part], took[i])
		}
	}

	fmt.Printf("%d runs, in milliseconds\n\n", *runs)
	fmt.Printf("%-34s %8s %8s %8s\n", "", "median", "fastest", "slowest")
	for _, part := range parts {
		t := times[part]
		slices.Sort(t)
		median := (t[(len(t)-1)/2] + t[len(t)/2]) / 2
		fmt.Printf("%-34s %8.2f %8.2f %8.2f\n", part, ms(median), ms(t[0]), ms(t[len(t)-1]))
	}
	fmt.Printf("\nNot counted: the first start of the new file took %.0f ms, because the system checks a new program once.\n", ms(first))
	fmt.Println("The unit tests are compiled once. Their time is one whole process, from start to exit.")
}

// once runs each part one time and returns how long the parts took.
func once(bin, rules, dir string) []time.Duration {
	var took []time.Duration
	timed := func(f func() error) {
		began := time.Now()
		if err := f(); err != nil {
			log.Fatal(err)
		}
		took = append(took, time.Since(began))
	}
	var p *program.Program
	call := func(method, path, body string, want int) func() error {
		return func() error {
			status, answer, err := program.Call(http.DefaultClient, method, p.URL+path, body)
			if err == nil && status != want {
				err = fmt.Errorf("%s %s answered %d %s; want %d", method, path, status, answer, want)
			}
			return err
		}
	}
	timed(func() (err error) { p, err = program.Start(bin); return err })
	timed(call("POST", "/disputes", program.NewDispute, 201))
	timed(call("GET", "/disputes/D-1", "", 200))
	timed(call("POST", "/disputes/D-1/evidence", `{"text":"courier record: delivered 20 February to 14 Harbour Street, Flat 3, signed for"}`, 200))
	timed(func() error { return p.Stop() })
	var all time.Duration
	for _, t := range took {
		all += t
	}
	took = append(took, all)
	// A new name each time, or go build would find that the file is up to date.
	timed(func() error {
		again, err := os.MkdirTemp(dir, "build-")
		if err == nil {
			_, err = program.Build(again)
		}
		return err
	})
	timed(func() error { return exec.Command(rules).Run() })
	return took
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
