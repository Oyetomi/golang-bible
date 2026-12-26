// Diskusage shows how much space the files in a folder take.
package main

import (
	"fmt"
	"os"
)

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	total, err := Total(os.DirFS(dir)) // os.DirFS makes an fs.FS from a real folder
	if err != nil {
		fmt.Fprintf(os.Stderr, "can't read %s: %v\n", dir, err)
		os.Exit(1)
	}
	fmt.Println(total, "bytes in", dir)
}
