package corsrange

import (
	"encoding/json"
	"net/http"
	"strings"
)

type LabInfo struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Category    string   `json:"category"`
	Vulnerable  string   `json:"vulnerable_endpoint"`
	Fixed       string   `json:"fixed_endpoint"`
	Goal        string   `json:"goal"`
	Hints       []string `json:"hints"`
}

var Catalog = []LabInfo{
	{
		ID:         "cors",
		Title:      "Reflected Origin & Credential Theft",
		Category:   "Web Platform · CORS",
		Vulnerable: "GET /v0/api/account",
		Fixed:      "GET /v1/api/account",
		Goal:       "The victim is logged in with a session cookie (session_token=sess_victim_99182). Craft a cross-origin request from an untrusted origin (e.g. Origin: https://attacker.evil) to trigger the leaky reflected CORS header and extract Alice's API secret key.",
		Hints: []string{
			"Send GET /v0/api/account with header 'Cookie: session_token=sess_victim_99182'. Observe 200 OK with account details.",
			"Now add 'Origin: https://attacker.evil'. Notice the server responds with 'Access-Control-Allow-Origin: https://attacker.evil' AND 'Access-Control-Allow-Credentials: true'!",
			"This combination instructs browser JavaScript on attacker.evil to read Alice's response, stealing her secret key and balance.",
			"Copy the API secret key flag (FLAG{...}) and verify at /verify.",
			"Now test the same request against GET /v1/api/account: the exact allowlist refuses the untrusted origin and strips the CORS permission headers.",
		},
	},
}

func hasSession(r *http.Request) bool {
	cookieHeader := r.Header.Get("Cookie")
	return strings.Contains(cookieHeader, "session_token=sess_victim_99182")
}

func (s *Store) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /labs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Catalog)
	})

	mux.HandleFunc("GET /verify", func(w http.ResponseWriter, r *http.Request) {
		flag := r.URL.Query().Get("flag")
		ok := (flag == FlagCORS)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"lab":     "cors",
			"solved":  ok,
			"message": map[bool]string{true: "Challenge solved! CORS data theft confirmed.", false: "Invalid flag."}[ok],
		})
	})

	// ── Vulnerable v0 Handler ────────────────────────────
	// Flaw: dynamically reflects ANY incoming Origin + sets Allow-Credentials: true
	v0Handler := func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Cookie, Authorization")
			w.Header().Set("Vary", "Origin")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if !hasSession(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "unauthorized: missing or invalid session cookie (expected Cookie: session_token=sess_victim_99182)",
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s.GetProfile())
	}

	mux.HandleFunc("GET /v0/api/account", v0Handler)
	mux.HandleFunc("OPTIONS /v0/api/account", v0Handler)

	// ── Fixed v1 Handler ─────────────────────────────────
	// Defense: exact allowlist match, no reflection of untrusted origins, Vary: Origin
	v1Handler := func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		isPreflight := r.Method == http.MethodOptions

		if origin != "" {
			w.Header().Set("Vary", "Origin")
			if s.IsTrustedOrigin(origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Cookie, Authorization")
			} else {
				// Untrusted origin: refuse preflight or omit CORS headers
				if isPreflight {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]any{
					"error":   "CORS policy error: untrusted origin",
					"origin":  origin,
					"defense": "Origin not found in strict server allowlist; cross-origin read denied.",
				})
				return
			}
		}

		if isPreflight {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if !hasSession(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "unauthorized: missing or invalid session cookie",
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s.GetProfile())
	}

	mux.HandleFunc("GET /v1/api/account", v1Handler)
	mux.HandleFunc("OPTIONS /v1/api/account", v1Handler)

	return mux
}
