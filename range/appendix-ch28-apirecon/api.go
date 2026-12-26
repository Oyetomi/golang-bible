package apireconrange

import (
	"encoding/json"
	"io"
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
		ID:         "ratelimit",
		Title:      "Token Bucket Rate Limit Bypass via IP Header Spoofing",
		Category:   "API Abuse · Rate Limiting",
		Vulnerable: "POST /v0/api/recover/verify",
		Fixed:      "POST /v1/api/recover/verify",
		Goal:       "The password recovery PIN verification endpoint restricts attempts to 5 per client before returning HTTP 429. Exploit trust in client-supplied headers (X-Forwarded-For or X-Real-IP) to rotate client identities, brute force the 3-digit PIN ('742'), and leak FlagRateLimit.",
		Hints: []string{
			"Send POST /v0/api/recover/verify with body {\"pin\":\"000\"}. Observe remaining attempts.",
			"Send 5 failed attempts with header 'X-Forwarded-For: 10.0.0.1'. Attempt 6 returns HTTP 429 Too Many Requests.",
			"Rotate the header: 'X-Forwarded-For: 10.0.0.2'. Notice the attempt counter resets because the server keys buckets on the spoofed header.",
			"Brute force or iterate to the secret PIN '742' while rotating headers to recover FlagRateLimit.",
			"Now test POST /v1/api/recover/verify: v1 extracts IP strictly from r.RemoteAddr and aggregates IPv6 into /64 subnets, defeating header spoofing.",
		},
	},
	{
		ID:         "oracle",
		Title:      "Filter Comparison Binary Search Oracle",
		Category:   "API Recon · Information Disclosure",
		Vulnerable: "GET /v0/api/account/filter",
		Fixed:      "GET /v1/api/account/filter",
		Goal:       "The account filter endpoint supports inequality operators (?id_gt=probe). Exploit this blind filter oracle using binary search across the identifier space to discover the hidden secret admin account ('usr_sec_9941') and extract FlagOracle.",
		Hints: []string{
			"Query GET /v0/api/account/filter?id_gt=usr_sec_5000. Inspect the response indicating whether matches exist.",
			"Perform a binary search across usr_sec_0000 to usr_sec_9999 by observing 'matched: true/false' or 'count'.",
			"When id_gt=usr_sec_9940 returns matched: true and id_gt=usr_sec_9941 returns matched: false, the secret ID is usr_sec_9941.",
			"Fetch the complete secret record via GET /v0/api/account/filter?id=usr_sec_9941 to reveal FlagOracle.",
			"Query GET /v1/api/account/filter?id_gt=usr_sec_5000: v1 strictly rejects inequality operators on identity fields with HTTP 400.",
		},
	},
}

type RecoveryPINRequest struct {
	PIN string `json:"pin"`
}

func parsePIN(r *http.Request) string {
	var req RecoveryPINRequest
	body, err := io.ReadAll(r.Body)
	if err == nil && len(body) > 0 {
		if json.Unmarshal(body, &req) == nil && req.PIN != "" {
			return strings.TrimSpace(req.PIN)
		}
	}
	if p := r.FormValue("pin"); p != "" {
		return strings.TrimSpace(p)
	}
	return strings.TrimSpace(r.URL.Query().Get("pin"))
}

func (s *Store) Routes() http.Handler {
	mux := http.NewServeMux()

	// ── Catalog & Diagnostic Endpoint ─────────────────────
	mux.HandleFunc("GET /labs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Catalog)
	})

	// ── Reset Endpoint ───────────────────────────────────
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		s.Reset()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"status":  "reset",
			"message": "attempt counters and rate limiter buckets have been reset",
		})
	})

	// ── Verification Endpoint ────────────────────────────
	mux.HandleFunc("GET /verify", func(w http.ResponseWriter, r *http.Request) {
		flag := r.URL.Query().Get("flag")
		lab := r.URL.Query().Get("lab")

		w.Header().Set("Content-Type", "application/json")

		if flag == FlagRateLimit {
			json.NewEncoder(w).Encode(map[string]any{
				"lab":     "ratelimit",
				"solved":  true,
				"message": "Challenge solved! Token bucket rate limit bypassed via IP header spoofing.",
			})
			return
		}

		if flag == FlagOracle {
			json.NewEncoder(w).Encode(map[string]any{
				"lab":     "oracle",
				"solved":  true,
				"message": "Challenge solved! Secret admin identifier extracted via binary search filter oracle.",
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

	// ── Flaw 1: Rate Limiting Endpoints ───────────────────
	// Vulnerable v0: extracts client IP from spoofable X-Forwarded-For or X-Real-IP headers
	mux.HandleFunc("POST /v0/api/recover/verify", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		pin := parsePIN(r)
		if pin == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "missing recovery PIN in request (provide JSON {\"pin\":\"...\"} or form pin)",
			})
			return
		}

		clientIP := ExtractV0ClientIP(r)
		ok, attempts, err := s.V0VerifyPIN(clientIP, pin)
		if err == ErrRateLimitExceeded {
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]any{
				"error":               "rate limit exceeded: maximum 5 attempts per client identifier",
				"client_ip":           clientIP,
				"max_attempts":        MaxAttempts,
				"retry_after_seconds": 60,
			})
			return
		}

		if err == ErrInvalidPIN {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error":              "invalid recovery PIN",
				"client_ip":          clientIP,
				"attempts_used":      attempts,
				"attempts_remaining": MaxAttempts - attempts,
			})
			return
		}

		if ok {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]any{
				"status":    "success",
				"message":   "Recovery PIN verified successfully. Identity confirmed.",
				"client_ip": clientIP,
				"flag":      FlagRateLimit,
			})
			return
		}
	})

	// Fixed v1: extracts client IP strictly from r.RemoteAddr and aggregates IPv6 into /64 blocks
	mux.HandleFunc("POST /v1/api/recover/verify", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		pin := parsePIN(r)
		if pin == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "missing recovery PIN in request (provide JSON {\"pin\":\"...\"} or form pin)",
			})
			return
		}

		clientIP := ExtractV1ClientIP(r)
		ok, attempts, err := s.V1VerifyPIN(clientIP, pin)
		if err == ErrRateLimitExceeded {
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]any{
				"error":               "rate limit exceeded: maximum 5 attempts per client IP/subnet",
				"client_ip":           clientIP,
				"max_attempts":        MaxAttempts,
				"retry_after_seconds": 60,
			})
			return
		}

		if err == ErrInvalidPIN {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error":              "invalid recovery PIN",
				"client_ip":          clientIP,
				"attempts_used":      attempts,
				"attempts_remaining": MaxAttempts - attempts,
			})
			return
		}

		if ok {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]any{
				"status":    "success",
				"message":   "Recovery PIN verified successfully.",
				"client_ip": clientIP,
				"flag":      FlagRateLimit,
			})
			return
		}
	})

	// ── Flaw 2: Filter Comparison Binary Search Oracle ─────
	// Vulnerable v0: supports comparison parameter ?id_gt={val} allowing blind binary search
	mux.HandleFunc("GET /v0/api/account/filter", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		idExact := r.URL.Query().Get("id")
		if idExact == "" {
			idExact = r.URL.Query().Get("id_eq")
		}
		idGt := r.URL.Query().Get("id_gt")
		idLt := r.URL.Query().Get("id_lt")
		prefix := r.URL.Query().Get("prefix")
		role := r.URL.Query().Get("role")

		// Exact ID lookup
		if idExact != "" {
			acc, found := s.GetAccountByID(idExact)
			if !found {
				w.WriteHeader(http.StatusNotFound)
				json.NewEncoder(w).Encode(map[string]any{
					"matched": false,
					"count":   0,
					"error":   "account not found",
				})
				return
			}
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]any{
				"matched": true,
				"count":   1,
				"account": acc,
			})
			return
		}

		// Inequality/Range filter oracle
		if idGt != "" || idLt != "" || prefix != "" || role != "" {
			matched, count, _ := s.FilterAccountsV0("", idGt, idLt, prefix, role)
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]any{
				"filter": map[string]string{
					"field":  "id",
					"id_gt":  idGt,
					"id_lt":  idLt,
					"prefix": prefix,
					"role":   role,
				},
				"matched": matched,
				"count":   count,
			})
			return
		}

		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{
			"error": "missing filter parameter; specify ?id_gt=... or ?id=...",
		})
	})

	// Fixed v1: rejects inequality operators on identifier fields with HTTP 400
	mux.HandleFunc("GET /v1/api/account/filter", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		for _, param := range []string{"id_gt", "id_gte", "id_lt", "id_lte"} {
			if r.URL.Query().Has(param) {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]any{
					"error":    "400 Bad Request: range operators disallowed on identity fields",
					"field":    "id",
					"operator": param,
					"defense":  "Relational range operators are disallowed on unique identity keys to prevent binary search enumeration.",
				})
				return
			}
		}

		idExact := r.URL.Query().Get("id")
		if idExact == "" {
			idExact = r.URL.Query().Get("id_eq")
		}

		if idExact != "" {
			acc, found := s.GetAccountByID(idExact)
			if !found {
				w.WriteHeader(http.StatusNotFound)
				json.NewEncoder(w).Encode(map[string]any{
					"matched": false,
					"count":   0,
					"error":   "account not found",
				})
				return
			}
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]any{
				"matched": true,
				"count":   1,
				"account": acc,
			})
			return
		}

		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{
			"error": "missing filter parameter; specify ?id=...",
		})
	})

	return mux
}
