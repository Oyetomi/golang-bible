// Shiftboard serves a café's shift board over HTTP.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"shiftboard/board"
	"shiftboard/web"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	flag.Parse()
	srv := &http.Server{
		Addr:    *addr,
		Handler: web.New(board.New()),
		// Without these, a client that stalls keeps its connection forever.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	log.Printf("the shift board is on http://%s/shifts", *addr)
	log.Fatal(srv.ListenAndServe())
}
