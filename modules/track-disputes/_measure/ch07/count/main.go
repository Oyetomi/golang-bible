// Count prints how much code each version of the templates has, and then the two
// designs of the disputes screen.
package main

import (
	"fmt"
	"log"
	"path/filepath"

	"measure/tree"
)

func main() {
	for _, version := range []string{"plain", "layered", "core/form", "core/actions"} {
		files, err := tree.Files(version)
		if err != nil {
			log.Fatal(err)
		}
		all, folders := 0, map[string]bool{}
		for _, f := range files {
			n, err := tree.CodeLines(f)
			if err != nil {
				log.Fatal(err)
			}
			fmt.Printf("%5d  %s\n", n, f)
			all += n
			folders[filepath.Dir(f)] = true
		}
		fmt.Printf("%5d  %s: %d file(s) in %d package(s)\n\n", all, version, len(files), len(folders))
	}
	fmt.Println("Lines that hold code. Blank lines, comments and tests don't count, and")
	fmt.Println("neither does the web package, which all of them use.")
}
