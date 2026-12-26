package toolingrange

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type LabInfo struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Category           string   `json:"category"`
	VulnerableEndpoint string   `json:"vulnerable_endpoint"`
	FixedEndpoint      string   `json:"fixed_endpoint"`
	Goal               string   `json:"goal"`
	Hints              []string `json:"hints"`
}

var Catalog = []LabInfo{
	{
		ID:                 "authz",
		Title:              "Multi-Tenant IDOR & Authz-Matrix Fuzzer",
		Category:           "Authorization & Access Control",
		VulnerableEndpoint: "GET /v0/api/documents/{id}",
		FixedEndpoint:      "GET /v1/api/documents/{id}",
		Goal:               "Exploit cross-tenant document authorization failure on /v0/api/documents/doc_alice_99 using Bob's Bearer token (tok_bob_441) to exfiltrate Alice's confidential compliance flag.",
		Hints: []string{
			"Send GET /v0/api/documents/doc_bob_202 with header 'Authorization: Bearer tok_bob_441'. Observe 200 OK with Bob's document.",
			"Now request Alice's document: GET /v0/api/documents/doc_alice_99 with Bob's token.",
			"Notice v0 verifies that the token is valid, but fails to assert caller ownership (doc.OwnerID == caller.ID), leaking FlagAuthz.",
			"Notice also the existence oracle: querying an invalid document ID returns 404, while another tenant's document returns 200.",
			"Test the same request against GET /v1/api/documents/doc_alice_99: v1 enforces strict ownership and returns uniform 404 for missing and foreign documents.",
		},
	},
	{
		ID:                 "probe",
		Title:              "Adaptive Probing & Soft-404 Cloaking",
		Category:           "Reconnaissance & Endpoint Discovery",
		VulnerableEndpoint: "GET /v0/internal/{path}",
		FixedEndpoint:      "GET /v1/internal/{path}",
		Goal:               "Uncover the cloaked administrative diagnostics endpoint hiding behind soft-404 responses while pacing requests to avoid anti-scanning rate limits.",
		Hints: []string{
			"Sending rapid unpaced bursts to /v0/internal/* triggers HTTP 429 Too Many Requests.",
			"Decoy paths such as /v0/internal/metrics return soft-404 (HTTP 200 OK with body '{\"error\":\"not found\"}').",
			"Use response classification to inspect response bodies rather than relying purely on status codes.",
			"Paced probing of /v0/internal/diagnostics returns the real diagnostic report with FlagProbe.",
			"Compare against /v1/internal/* which returns standard RFC HTTP 404 status codes for non-existent routes.",
		},
	},
}

func extractBearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	return ""
}

func (s *Store) Routes() http.Handler {
	mux := http.NewServeMux()

	// ── Catalog & Verification ───────────────────────────
	mux.HandleFunc("GET /labs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Catalog)
	})

	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		s.Reset()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "reset",
			"message": "Document store and rate limiter state reset to initial conditions",
		})
	})

	mux.HandleFunc("GET /verify", func(w http.ResponseWriter, r *http.Request) {
		lab := r.URL.Query().Get("lab")
		flag := strings.TrimSpace(r.URL.Query().Get("flag"))

		w.Header().Set("Content-Type", "application/json")

		var solvedLab string
		var ok bool

		switch lab {
		case "authz":
			ok = (flag == FlagAuthz)
			solvedLab = "authz"
		case "probe":
			ok = (flag == FlagProbe)
			solvedLab = "probe"
		default:
			if flag == FlagAuthz {
				ok = true
				solvedLab = "authz"
			} else if flag == FlagProbe {
				ok = true
				solvedLab = "probe"
			}
		}

		if ok {
			json.NewEncoder(w).Encode(map[string]any{
				"lab":     solvedLab,
				"solved":  true,
				"message": fmt.Sprintf("Challenge %s solved! Flag verified.", solvedLab),
			})
			return
		}

		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{
			"lab":    lab,
			"solved": false,
			"error":  "invalid flag for challenge",
		})
	})

	// ── Flaw 1: Multi-Tenant IDOR (Vulnerable v0) ────────
	// Checks that token is valid, but omits ownership verification.
	// Bob can read Alice's documents, leaking FlagAuthz.
	// Returns 401 for bad token, but 404 for missing doc (creating an existence oracle).
	mux.HandleFunc("GET /v0/api/documents/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		token := extractBearerToken(r)
		_, authenticated := s.Authenticate(token)
		if !authenticated {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "unauthorized: invalid or missing bearer token",
			})
			return
		}

		id := r.PathValue("id")
		doc, exists := s.GetDocumentV0(id)
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "document not found",
			})
			return
		}

		// Vulnerable: no ownership check (doc.OwnerID == caller.ID)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(doc)
	})

	// ── Flaw 1: Fixed Authorization (Secure v1) ──────────
	// Enforces strict ownership: WHERE id = ? AND owner_id = caller.ID
	// Returns uniform 404 for both non-existent and foreign documents.
	mux.HandleFunc("GET /v1/api/documents/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		token := extractBearerToken(r)
		caller, authenticated := s.Authenticate(token)
		if !authenticated {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "unauthorized: invalid or missing bearer token",
			})
			return
		}

		id := r.PathValue("id")
		doc, exists := s.GetDocumentV1(id, caller.ID)
		if !exists {
			// Uniform 404: prevents existence oracle and blocks cross-tenant reads
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "document not found",
			})
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(doc)
	})

	// ── Flaw 2: Soft-404 Cloaking & Adaptive Probing (v0) ─
	// Decoy paths return HTTP 200 with {"error":"not found"} (soft-404).
	// Real path (/v0/internal/diagnostics) returns diagnostic report with FlagProbe.
	// Fast indiscriminate scanning triggers 429 Too Many Requests.
	mux.HandleFunc("GET /v0/internal/{path...}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		// Rate limiting check: requires pacing
		if !s.AllowInternalV0() {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "too many requests: pacing required (rate limit exceeded)",
			})
			return
		}

		path := strings.Trim(r.PathValue("path"), "/")
		if path == "diagnostics" {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(s.GetDiagnostics())
			return
		}

		// Decoy path: cloaked soft-404 (Status 200 OK with error body)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"error":   "not found",
			"message": "resource not found",
		})
	})

	// ── Flaw 2: Hardened Uniform Status Codes (v1) ─────────
	// Non-existent routes return standard RFC HTTP 404.
	mux.HandleFunc("GET /v1/internal/{path...}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		path := strings.Trim(r.PathValue("path"), "/")
		if path == "diagnostics" {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(s.GetDiagnostics())
			return
		}

		// Standard RFC HTTP 404
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{
			"error":   "not found",
			"message": "resource not found",
		})
	})

	return mux
}
