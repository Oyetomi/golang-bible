// Size counts the lines of code in the package network, without comments, empty
// lines and tests. That's what the layer costs before anybody changes anything.
package main

import (
	"fmt"
	"go/scanner"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	sum := 0
	for _, dir := range []string{"internal/network", "internal/network/pgrecords", "internal/network/fakenet"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			log.Fatal("run this in the system's folder: ", err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			n := lines(f)
			fmt.Printf("%4d  %s\n", n, f)
			if dir == "internal/network" {
				sum += n
			}
		}
	}
	fmt.Printf("%4d  in internal/network, without pgrecords or the fake\n", sum)
	fmt.Printf("%4d  cmd/disputesd/network.go\n", lines("cmd/disputesd/network.go"))
}

// lines counts the lines that have at least one token on them.
func lines(path string) int {
	text, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	set := token.NewFileSet()
	file := set.AddFile(path, -1, len(text))
	var s scanner.Scanner
	s.Init(file, text, nil, 0) // comments are skipped
	seen := map[int]bool{}
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return len(seen)
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue // the scanner adds these itself
		}
		first := file.Line(pos)
		for i := range strings.Count(lit, "\n") + 1 {
			seen[first+i] = true
		}
	}
}
