package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	"vaultrange"
)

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
	port := "8612"
	if p := os.Getenv("PORT"); p != "" {
		port = p
	}

	addr := "127.0.0.1:" + port
	store := vaultrange.NewStore()
	mux := http.NewServeMux()
	vaultrange.RegisterRoutes(mux, store)

	handler := loopbackOnlyMiddleware(mux)

	fmt.Println("════════════════════════════════════════════════════════════════")
	fmt.Printf(" Chapter 12: The Card Vault Range on http://%s\n", addr)
	fmt.Println(" Targets: /v0/api/vault/transfer (HMAC Replay Attack)")
	fmt.Println("          /v0/api/vault/verify-pin (Side-Channel Timing Leak)")
	fmt.Println(" Hardened: /v1/api/vault/transfer (Timestamp & Nonce Replay Defense)")
	fmt.Println("           /v1/api/vault/verify-pin (Constant-Time Verification)")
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

	if err := http.Serve(ln, handler); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}
