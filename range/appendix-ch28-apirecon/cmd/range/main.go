// Command range serves Chapter 28's API Recon & Abuse at Scale practice target.
// It listens on loopback only (127.0.0.1:8628) and refuses non-loopback clients.
package main

import (
	"flag"
	"log"
	"net"
	"net/http"

	"apireconrange"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8628", "listen address (must be loopback)")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		log.Fatalf("refusing to listen on %q: practice range is loopback-only for safety", *addr)
	}

	store := apireconrange.NewStore()
	mux := store.Routes()

	guard := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !net.ParseIP(h).IsLoopback() {
			http.Error(w, "forbidden: practice range is loopback-only", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})

	log.Printf("═══════════════════════════════════════════════════════════════")
	log.Printf(" Chapter 28 API Recon & Abuse at Scale Range (Loopback Only)")
	log.Printf(" Target running on: http://%s", *addr)
	log.Printf(" Catalog & hints:   http://%s/labs", *addr)
	log.Printf(" Flag verification: http://%s/verify?flag=<flag>", *addr)
	log.Printf("═══════════════════════════════════════════════════════════════")
	log.Fatal(http.ListenAndServe(*addr, guard))
}
