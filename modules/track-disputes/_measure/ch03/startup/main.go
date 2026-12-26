// Startup measures what pgtest costs a package's tests: the start of a private
// server, once, and then a fresh place for each test.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/pgtest"
)

func main() {
	runs := flag.Int("runs", 10, "how many servers to start")
	one := flag.Bool("one", false, "measure in this process, which starts one server")
	flag.Parse()
	do := func() error { return measure(*runs) }
	if *one {
		do = once
	}
	if err := do(); err != nil {
		log.Fatal(err)
	}
}

// A process has one server, so each run is a process of its own.
func measure(runs int) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	var starts, schemas, databases []time.Duration
	for run := range runs + 1 {
		out, err := exec.Command(self, "-one").CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		var times [3]time.Duration
		for i, field := range strings.Fields(string(out)) {
			if times[i], err = time.ParseDuration(field); err != nil {
				return err
			}
		}
		if run == 0 {
			continue // the operating system reads the programs from the disk once
		}
		starts, schemas, databases = append(starts, times[0]), append(schemas, times[1]), append(databases, times[2])
	}
	fmt.Printf("%-42s %10s   %s\n", "", "median", "range")
	show("start a private server, once per package", starts)
	show("make and remove a schema, once per test", schemas)
	show("make and remove a database instead", databases)
	return nil
}

func show(name string, times []time.Duration) {
	slices.Sort(times)
	ms := func(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond)) }
	fmt.Printf("%-42s %10s   %s to %s\n", name, ms(times[len(times)/2]), ms(times[0]), ms(times[len(times)-1]))
}

func once() (err error) {
	ctx := context.Background()
	begin := time.Now()
	address, remove, err := pgtest.Open(ctx)
	if err != nil {
		return err
	}
	start := time.Since(begin)
	defer func() { err = errors.Join(err, remove()) }()
	conn, err := pgx.Connect(ctx, address)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	fmt.Println(start)
	for _, kind := range []string{"SCHEMA", "DATABASE"} {
		const tries = 20
		begin := time.Now()
		for range tries {
			for _, verb := range []string{"CREATE ", "DROP "} {
				if _, err := conn.Exec(ctx, verb+kind+" fresh"); err != nil {
					return err
				}
			}
		}
		fmt.Println(time.Since(begin) / tries)
	}
	return nil
}
