// With reads the network's notices from a file, puts them through the layer, and
// prints what six parts of Meridian make of them. The folder without does the same
// without a layer.
package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log"
	"os"

	"meridian/internal/network"
)

func main() {
	log.SetFlags(0)
	text, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	var raws []jsontext.Value
	if err := json.Unmarshal(text, &raws); err != nil {
		log.Fatal(err)
	}
	var all []network.News
	for _, raw := range raws {
		news, err := network.Read(raw)
		if err != nil {
			log.Fatal(err)
		}
		all = append(all, news)
	}
	for _, n := range all {
		fmt.Printf("ledger: %s\nmail:   %s\n", book(n), mail(n))
	}
	fmt.Println("urgent:", worklist(all))
	fmt.Println("fees:  ", fees(all))
	fmt.Println("report:", report(all))
	fmt.Println("risk:  ", risk(all))
}
