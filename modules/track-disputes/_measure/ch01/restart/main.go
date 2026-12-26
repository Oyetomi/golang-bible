// Restart shows what happens to a dispute when the real program stops and starts
// again.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"meridian/measure/program"
)

func main() {
	dir, err := os.MkdirTemp("", "disputes-restart-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	bin, err := program.Build(dir)
	if err != nil {
		log.Fatal(err)
	}

	p := start(bin)
	call(p, "POST", "/disputes", program.NewDispute)
	call(p, "GET", "/disputes/D-1", "")
	if err := p.Stop(); err != nil {
		log.Fatal(err)
	}
	fmt.Print("-- stop signal; the program finished and exited with status 0\n\n")

	p = start(bin)
	call(p, "GET", "/disputes/D-1", "")
	if err := p.Stop(); err != nil {
		log.Fatal(err)
	}
}

func start(bin string) *program.Program {
	p, err := program.Start(bin)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print("-- disputesd started\n\n")
	return p
}

func call(p *program.Program, method, path, body string) {
	status, answer, err := program.Call(http.DefaultClient, method, p.URL+path, body)
	if err != nil {
		log.Fatal(err)
	}
	program.Print(os.Stdout, method, path, body, status, answer)
}
