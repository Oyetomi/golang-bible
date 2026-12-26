package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

// run is the whole program. It returns the exit code: 0 when the folder was
// measured, 1 when it can't be read, 2 when the command was typed wrong.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("diskusage", flag.ContinueOnError)
	flags.SetOutput(stderr)
	n := flags.Int("n", 10, "how many files to list")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0 // asking for help with -h is not a mistake
	} else if err != nil {
		return 2
	}
	if *n < 0 {
		fmt.Fprintln(stderr, "-n can't be below zero")
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintln(stderr, "give one folder, and put -n in front of it")
		return 2
	}

	dir := cmp.Or(flags.Arg(0), ".")
	report, err := Scan(os.DirFS(dir), *n)
	if err != nil {
		fmt.Fprintf(stderr, "can't read %s: %v\n", dir, err)
		return 1
	}
	for _, path := range report.Skipped {
		fmt.Fprintf(stderr, "skipped %s: can't read it\n", path)
	}
	for _, f := range report.Largest {
		fmt.Fprintf(stdout, "%8s  %s\n", Human(f.Size), f.Path)
	}
	fmt.Fprintf(stdout, "%8s  total\n", Human(report.Total))
	return 0
}
