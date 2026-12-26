package main

import (
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	"tlsprintrange"
)

// loopbackOnlyMiddleware ensures that only connections originating from loopback
// interfaces (127.0.0.1, ::1) are accepted by the practice range.
func loopbackOnlyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			http.Error(w, "Access forbidden: range is loopback-only", http.StatusForbidden)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "*")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	port := "8622"
	if p := os.Getenv("PORT"); p != "" {
		port = p
	}

	addr := "127.0.0.1:" + port

	// Verify loopback configuration before binding
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		log.Fatalf("refusing to listen on %q: practice range is loopback-only for safety", addr)
	}

	// Generate in-memory self-signed ECDSA TLS certificate (no files on disk)
	cert, err := tlsprintrange.GenerateSelfSignedCert()
	if err != nil {
		log.Fatalf("failed to generate in-memory TLS certificate: %v", err)
	}

	store := tlsprintrange.NewStore()
	mux := http.NewServeMux()
	tlsprintrange.RegisterRoutes(mux, store)

	handler := loopbackOnlyMiddleware(mux)

	// Configure TLS server with ClientHello inspection
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
			store.RecordClientHello(chi)
			return nil, nil // return nil to use base Config
		},
	}

	fmt.Println("════════════════════════════════════════════════════════════════")
	fmt.Printf(" Chapter 22: TLS Fingerprinting Practice Range on https://%s\n", addr)
	fmt.Println(" In-Memory TLS: ECDSA P-256 self-signed certificate active")
	fmt.Println(" Targets: /v0/api/intel (Naive UA) & /v1/api/intel (Deep JA3 Gate)")
	fmt.Println(" Catalog:   https://127.0.0.1:8622/labs")
	fmt.Println(" Verify:    https://127.0.0.1:8622/verify?lab=<lab>&flag=<flag>")
	fmt.Println("════════════════════════════════════════════════════════════════")

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if strings.Contains(err.Error(), "address already in use") {
			fmt.Printf("Server already running on %s\n", addr)
			return
		}
		log.Fatalf("failed to listen on %s: %v", addr, err)
	}
	defer ln.Close()

	tlsListener := tls.NewListener(ln, tlsConfig)

	server := &http.Server{
		Handler: handler,
	}

	if err := server.Serve(tlsListener); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server exited: %v", err)
	}
}
