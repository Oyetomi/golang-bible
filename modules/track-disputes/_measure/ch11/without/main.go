// Without does the same as with, and has no layer. The network's notice goes to
// every part as it came. One file, notice.go, holds the type and helpers for the
// amounts and the times, as a careful programmer would do it.
package main

import (
	"encoding/json/v2"
	"fmt"
	"log"
	"os"
)

func main() {
	log.SetFlags(0)
	text, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	var all []Notice
	if err := json.Unmarshal(text, &all); err != nil {
		log.Fatal(err)
	}
	for _, n := range all {
		fmt.Printf("ledger: %s\nmail:   %s\n", book(n), mail(n))
	}
	fmt.Println("urgent:", worklist(all))
	fmt.Println("fees:  ", fees(all))
	fmt.Println("report:", report(all))
	fmt.Println("risk:  ", risk(all))
}
