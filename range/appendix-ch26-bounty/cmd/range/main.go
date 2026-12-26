// Command range serves Chapter 26's bug bounty practice target.
// It listens on loopback only (127.0.0.1:8626) and refuses any non-loopback client.
package main

import (
	"flag"
	"log"
	"net"
	"net/http"

	"bounty"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8626", "listen address (must be loopback)")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		log.Fatalf("refusing to listen on %q: practice range is loopback-only for safety", *addr)
	}

	store := bounty.NewStore()
	mux := store.Routes()

	// Double guard: enforce loopback listener and loopback remote address
	guard := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !net.ParseIP(h).IsLoopback() {
			http.Error(w, "forbidden: practice range is loopback-only", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})

	log.Printf("═══════════════════════════════════════════════════════════════")
	log.Printf(" Chapter 26 Bug Bounty Practice Range (Loopback Only)")
	log.Printf(" Target running on: http://%s", *addr)
	log.Printf(" Catalog & hints:   http://%s/labs", *addr)
	log.Printf(" Flag verification: http://%s/verify?lab=<id>&flag=<flag>", *addr)
	log.Printf("═══════════════════════════════════════════════════════════════")
	log.Fatal(http.ListenAndServe(*addr, guard))
}
