package main

import (
	"fmt"
	"io"
	"os"
)

// run is the whole program. It returns the exit code: 0 when the folder was
// measured, 1 when it can't be read, 2 when the command was typed wrong.
func run(args []string, stdout, stderr io.Writer) int {
	// TODO: this is main.go from step 1. Read -n, use Scan, and print the files.
	dir := "."
	if len(args) > 0 {
		dir = args[0]
	}
	total, err := Total(os.DirFS(dir))
	if err != nil {
		fmt.Fprintf(stderr, "can't read %s: %v\n", dir, err)
		return 1
	}
	fmt.Fprintln(stdout, total, "bytes in", dir)
	return 0
}
