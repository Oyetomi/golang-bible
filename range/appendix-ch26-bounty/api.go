package bounty

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type LabInfo struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Category   string   `json:"category"`
	Vulnerable string   `json:"vulnerable_endpoint"`
	Fixed      string   `json:"fixed_endpoint"`
	Goal       string   `json:"goal"`
	Hints      []string `json:"hints"`
}

var Catalog = []LabInfo{
	{
		ID:         "race",
		Title:      "TOCTOU Balance Overrun",
		Category:   "Concurrency & Logic",
		Vulnerable: "POST /v0/withdraw",
		Fixed:      "POST /v1/withdraw",
		Goal:       "The account holds $10. Each withdrawal requests $10. Fire concurrent requests to exploit the check-then-deduct race window, drive the balance negative, and capture the flag.",
		Hints: []string{
			"Send a single POST /v0/withdraw {\"amount\": 10}. The balance goes to 0.",
			"Reset the lab (POST /reset). The balance is $10 again.",
			"Fire 10 concurrent requests simultaneously using curl or Burp Turbo Intruder.",
			"Multiple requests pass the balance >= 10 check before any deduct commits. The balance drops negative and returns the flag.",
			"Try the same concurrency against POST /v1/withdraw — the atomic lock serializes them, and only 1 succeeds.",
		},
	},
	{
		ID:         "ssrf",
		Title:      "SSRF to Cloud Metadata",
		Category:   "Server-Side Request Forgery",
		Vulnerable: "POST /v0/fetch",
		Fixed:      "POST /v1/fetch",
		Goal:       "The backend fetches user-provided URLs. Target the simulated cloud metadata service (/latest/meta-data/iam/security-credentials/production-role) to exfiltrate IAM role credentials and extract the flag.",
		Hints: []string{
			"Target the internal metadata endpoint: http://127.0.0.1:8626/latest/meta-data/iam/security-credentials/production-role",
			"POST /v0/fetch with {\"url\": \"http://127.0.0.1:8626/latest/meta-data/iam/security-credentials/production-role\"}.",
			"The vulnerable fetcher issues a raw HTTP GET and returns the full JSON response containing the IAM Token flag.",
			"Try the same request against POST /v1/fetch — the safe dialer blocks loopback/private IPs and returns 403 Forbidden.",
		},
	},
}

type WithdrawRequest struct {
	Amount int64 `json:"amount"`
}

type FetchRequest struct {
	URL string `json:"url"`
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
		json.NewEncoder(w).Encode(map[string]any{
			"status":     "reset",
			"v0_balance": 10,
			"v1_balance": 10,
		})
	})

	mux.HandleFunc("GET /verify", func(w http.ResponseWriter, r *http.Request) {
		lab := r.URL.Query().Get("lab")
		flag := r.URL.Query().Get("flag")

		ok := false
		switch lab {
		case "race":
			ok = (flag == FlagRace)
		case "ssrf":
			ok = (flag == FlagSSRF)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"lab":     lab,
			"solved":  ok,
			"message": map[bool]string{true: "Challenge solved! Flag accepted.", false: "Invalid flag or challenge condition unmet."}[ok],
		})
	})

	// ── Simulated Cloud Metadata (IMDSv1 & IMDSv2) ──────
	mux.HandleFunc("GET /latest/meta-data/iam/security-credentials/production-role", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"Code":            "Success",
			"LastUpdated":     time.Now().UTC().Format(time.RFC3339),
			"Type":            "AWS-HMAC",
			"AccessKeyId":     "AKIA26BOUNTYEXAMPLE",
			"SecretAccessKey": "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
			"Token":           FlagSSRF,
			"Expiration":      time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339),
		})
	})

	// ── Vulnerable v0 Routes ─────────────────────────────
	mux.HandleFunc("POST /v0/withdraw", func(w http.ResponseWriter, r *http.Request) {
		var req WithdrawRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Amount <= 0 {
			req.Amount = 10
		}

		remaining, flag, err := s.V0Withdraw(req.Amount)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error":             err.Error(),
				"remaining_balance": remaining,
			})
			return
		}

		res := map[string]any{
			"success":           true,
			"withdrawn":         req.Amount,
			"remaining_balance": remaining,
		}
		if flag != "" {
			res["flag"] = flag
			res["alert"] = "Vulnerability triggered: balance overdrawn into negative territory via TOCTOU race!"
		}
		json.NewEncoder(w).Encode(res)
	})

	mux.HandleFunc("POST /v0/fetch", func(w http.ResponseWriter, r *http.Request) {
		var req FetchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.URL == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "missing 'url' field in request body"})
			return
		}

		// Vulnerable: raw http.Get with standard client, no IP resolution checks or CIDR filtering
		resp, err := http.Get(req.URL)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			json.NewEncoder(w).Encode(map[string]string{"error": fmt.Sprintf("fetch failed: %v", err)})
			return
		}
		defer resp.Body.Close()

		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)

		// Try parsing as JSON, else return raw string
		var rawJson any
		if err := json.Unmarshal(bodyBytes, &rawJson); err == nil {
			json.NewEncoder(w).Encode(map[string]any{
				"target_status": resp.StatusCode,
				"data":          rawJson,
			})
		} else {
			json.NewEncoder(w).Encode(map[string]any{
				"target_status": resp.StatusCode,
				"data":          string(bodyBytes),
			})
		}
	})

	// ── Fixed v1 Routes ──────────────────────────────────
	mux.HandleFunc("POST /v1/withdraw", func(w http.ResponseWriter, r *http.Request) {
		var req WithdrawRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Amount <= 0 {
			req.Amount = 10
		}

		remaining, err := s.V1Withdraw(req.Amount)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error":             err.Error(),
				"remaining_balance": remaining,
			})
			return
		}

		json.NewEncoder(w).Encode(map[string]any{
			"success":           true,
			"withdrawn":         req.Amount,
			"remaining_balance": remaining,
		})
	})

	mux.HandleFunc("POST /v1/fetch", func(w http.ResponseWriter, r *http.Request) {
		var req FetchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.URL == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "missing 'url' field in request body"})
			return
		}

		u, err := ValidateTargetURL(req.URL)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		safeClient := SafeHTTPClient()
		resp, err := safeClient.Get(u.String())
		if err != nil {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]any{
				"error":   fmt.Sprintf("SSRF blocked: %v", err),
				"defense": "Resolved destination IP is inside a forbidden private, loopback, or cloud link-local range.",
			})
			return
		}
		defer resp.Body.Close()

		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		json.NewEncoder(w).Encode(map[string]any{
			"target_status": resp.StatusCode,
			"data":          string(bodyBytes),
		})
	})

	return mux
}
