// Generator measures how long sqlc takes the first time, when Go has to build it,
// and how long after that. The modules are already downloaded.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"slices"
	"time"
)

func main() {
	runs := flag.Int("runs", 5, "how many first runs")
	flag.Parse()
	if err := measure(*runs); err != nil {
		log.Fatal(err)
	}
}

func measure(runs int) error {
	if err := generate(""); err != nil { // downloads what is missing
		return err
	}
	var first, later []time.Duration
	for range runs {
		cache, err := os.MkdirTemp("", "measure-generator-")
		if err != nil {
			return err
		}
		for _, times := range []*[]time.Duration{&first, &later} {
			begin := time.Now()
			if err := generate(cache); err != nil {
				return errors.Join(err, os.RemoveAll(cache))
			}
			*times = append(*times, time.Since(begin))
		}
		if err := os.RemoveAll(cache); err != nil {
			return err
		}
	}
	show("the first run, which builds sqlc", first)
	show("every later run", later)
	return nil
}

func show(name string, times []time.Duration) {
	slices.Sort(times)
	fmt.Printf("%-34s %5.1f s (%.1f to %.1f)\n", name, times[len(times)/2].Seconds(), times[0].Seconds(), times[len(times)-1].Seconds())
}

func generate(cache string) error {
	cmd := exec.Command("go", "tool", "-modfile=tools.mod", "sqlc", "generate")
	if cache != "" {
		cmd.Env = append(os.Environ(), "GOCACHE="+cache)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sqlc generate: %w\n%s", err, out)
	}
	return nil
}
