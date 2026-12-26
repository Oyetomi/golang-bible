package vaultrange

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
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
		ID:                 "replay",
		Title:              "HMAC Signature Replay Attack (Unsigned Timestamp & Nonce)",
		Category:           "Financial Security · Request Integrity",
		VulnerableEndpoint: "POST /v0/api/vault/transfer",
		FixedEndpoint:      "POST /v1/api/vault/transfer",
		Goal:               "The v0 transfer endpoint verifies an HMAC over the body but omits timestamp and nonce. Replay a signed $500 transfer request until the card vault balance drains below $0 to leak FlagReplay.",
		Hints: []string{
			"Compute HMAC-SHA256 signature over the JSON body using secret 'card_vault_secret_hmac_99182'.",
			"Send the transfer request with header 'X-Signature: <hex_hmac>'.",
			"In v0, replaying the exact same signed request deducts another $500 without rejection.",
			"Replay the request until the balance drops to or below $0 to capture FlagReplay.",
			"Notice that v1 rejects replays by requiring 'X-Timestamp' (within 30s) and 'X-Nonce' (one-time use).",
		},
	},
	{
		ID:                 "timing",
		Title:              "PIN Verification Side-Channel Timing Leak",
		Category:           "Financial Security · Cryptographic Primitives",
		VulnerableEndpoint: "POST /v0/api/vault/verify-pin",
		FixedEndpoint:      "POST /v1/api/vault/verify-pin",
		Goal:               "The v0 PIN verification endpoint performs a byte-by-byte comparison with early exit, leaking response timing proportional to matching prefix bytes. Submit PIN '4829' to capture FlagTiming.",
		Hints: []string{
			"Send POST /v0/api/vault/verify-pin with JSON body '{\"pin\": \"0000\"}' and observe immediate rejection.",
			"Sending matching prefixes ('4000', '4800', '4820') incurs measurably longer delays.",
			"Submitting the fully correct PIN '4829' succeeds and returns FlagTiming.",
			"Notice that v1 uses subtle.ConstantTimeCompare, eliminating timing side-channels regardless of input.",
		},
	},
}

type TransferRequest struct {
	Amount    float64 `json:"amount"`
	Recipient string  `json:"recipient"`
}

type PinRequest struct {
	Pin string `json:"pin"`
}

// ComputeHMAC computes hex-encoded HMAC-SHA256 over data with secret.
func ComputeHMAC(secret, data []byte) string {
	h := hmac.New(sha256.New, secret)
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// ComputeCanonicalHMAC computes hex-encoded HMAC-SHA256 over timestamp:nonce:body.
func ComputeCanonicalHMAC(secret []byte, ts int64, nonce string, body []byte) string {
	canonical := fmt.Sprintf("%d:%s:%s", ts, nonce, string(body))
	return ComputeHMAC(secret, []byte(canonical))
}

func parseTransferBody(r *http.Request) ([]byte, TransferRequest, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, TransferRequest{}, err
	}

	var req TransferRequest
	if len(body) > 0 {
		_ = json.Unmarshal(body, &req)
	}

	// Form values fallback
	if req.Amount == 0 && r.FormValue("amount") != "" {
		if amt, err := strconv.ParseFloat(r.FormValue("amount"), 64); err == nil {
			req.Amount = amt
		}
	}
	if req.Recipient == "" && r.FormValue("recipient") != "" {
		req.Recipient = r.FormValue("recipient")
	}

	// Default fallback
	if req.Amount <= 0 {
		req.Amount = 500.00
	}
	if req.Recipient == "" {
		req.Recipient = "acc_meridian_4412"
	}

	return body, req, nil
}

func parsePin(r *http.Request) (string, error) {
	// 1. Try URL query param
	if pin := r.URL.Query().Get("pin"); pin != "" {
		return pin, nil
	}

	// 2. Try JSON body
	body, err := io.ReadAll(r.Body)
	if err == nil && len(body) > 0 {
		var req PinRequest
		if err := json.Unmarshal(body, &req); err == nil && req.Pin != "" {
			return req.Pin, nil
		}
		// Try raw string if body is simple PIN
		trimmed := strings.TrimSpace(string(body))
		if len(trimmed) > 0 && !strings.HasPrefix(trimmed, "{") {
			return trimmed, nil
		}
	}

	// 3. Try Form value
	if pin := r.FormValue("pin"); pin != "" {
		return pin, nil
	}

	return "", errors.New("pin is required")
}

// naiveComparePIN compares strings byte-by-byte with early exit and a 15ms delay per matching byte.
func naiveComparePIN(submitted, realPIN string) bool {
	if len(submitted) != len(realPIN) {
		return false
	}
	for i := 0; i < len(submitted); i++ {
		if submitted[i] != realPIN[i] {
			return false
		}
		// Artificial micro-amplifier so network/timing measurement easily detects matching prefix
		time.Sleep(15 * time.Millisecond)
	}
	return true
}

func RegisterRoutes(mux *http.ServeMux, s *Store) *http.ServeMux {
	// Diagnostic catalog endpoint
	mux.HandleFunc("GET /labs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"status":     "ready",
			"chapter":    12,
			"title":      "Security for Financial Systems: The Card Vault",
			"balance":    s.GetBalance(),
			"challenges": Catalog,
		})
	})

	// Reset endpoint
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		s.Reset()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"status":  "reset",
			"balance": s.GetBalance(),
			"message": "Card vault balance reset to $1,000.00 and replay cache cleared",
		})
	})

	// Flag verification endpoint
	mux.HandleFunc("GET /verify", func(w http.ResponseWriter, r *http.Request) {
		lab := r.URL.Query().Get("lab")
		flag := strings.TrimSpace(r.URL.Query().Get("flag"))

		w.Header().Set("Content-Type", "application/json")

		if flag == FlagReplay || (lab == "replay" && flag == FlagReplay) {
			json.NewEncoder(w).Encode(map[string]any{
				"lab":     "replay",
				"solved":  true,
				"message": "Challenge solved! Replay attack on unsigned timestamp/nonce successfully drained the vault.",
			})
			return
		}

		if flag == FlagTiming || (lab == "timing" && flag == FlagTiming) {
			json.NewEncoder(w).Encode(map[string]any{
				"lab":     "timing",
				"solved":  true,
				"message": "Challenge solved! Side-channel timing comparison vulnerability exploited.",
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

	// ── FLAW 1: HMAC SIGNATURE REPLAY ATTACK (V0) ───────────────────
	// Diagnostic info for GET /v0/api/vault/transfer
	mux.HandleFunc("GET /v0/api/vault/transfer", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"endpoint":    "/v0/api/vault/transfer",
			"description": "Vulnerable transfer endpoint: accepts body-only HMAC signature; lacks timestamp and nonce verification.",
			"balance":     s.GetBalance(),
			"drained":     s.GetBalance() <= 0,
		})
	})

	// Vulnerable transfer endpoint: accepts body-only HMAC signature; lacks timestamp and nonce verification.
	mux.HandleFunc("POST /v0/api/vault/transfer", func(w http.ResponseWriter, r *http.Request) {
		sig := r.Header.Get("X-Signature")
		if sig == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "missing X-Signature header",
			})
			return
		}

		body, req, err := parseTransferBody(r)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"error": "failed to read request body"})
			return
		}

		// Verify HMAC over body only
		expectedSig := ComputeHMAC(s.GetHMACSecret(), body)
		if !strings.EqualFold(sig, expectedSig) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "invalid HMAC signature",
			})
			return
		}

		// Vulnerable: no timestamp check, no nonce check, overdraft allowed to drain below $0
		newBalance, drained := s.DeductV0(req.Amount)

		resp := map[string]any{
			"status":    "transferred",
			"recipient": req.Recipient,
			"amount":    req.Amount,
			"balance":   newBalance,
			"drained":   drained,
		}

		if drained {
			resp["flag"] = FlagReplay
			resp["message"] = fmt.Sprintf("Vault account drained (balance: $%.2f)! Replay attack exploited.", newBalance)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	// ── FLAW 1 HARDENED: TIMESTAMP & NONCE REPLAY DEFENSE (V1) ─────
	// Diagnostic info for GET /v1/api/vault/transfer
	mux.HandleFunc("GET /v1/api/vault/transfer", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"endpoint":    "/v1/api/vault/transfer",
			"description": "Hardened transfer endpoint: requires valid X-Timestamp (±30s) and unique X-Nonce.",
			"balance":     s.GetBalance(),
			"server_time": time.Now().Unix(),
		})
	})

	// Hardened transfer endpoint: requires valid X-Timestamp (±30s) and unique X-Nonce.
	mux.HandleFunc("POST /v1/api/vault/transfer", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		// 1. Verify X-Timestamp
		tsStr := r.Header.Get("X-Timestamp")
		if tsStr == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "missing X-Timestamp header",
			})
			return
		}

		ts, err := strconv.ParseInt(tsStr, 10, 64)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "invalid X-Timestamp format: must be integer unix epoch",
			})
			return
		}

		now := time.Now().Unix()
		if math.Abs(float64(now-ts)) > 30 {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{
				"error":       "stale or invalid timestamp: must be within 30 seconds of server time",
				"server_time": now,
				"client_time": ts,
			})
			return
		}

		// 2. Verify X-Nonce
		nonce := r.Header.Get("X-Nonce")
		if nonce == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "missing X-Nonce header",
			})
			return
		}

		// 3. Verify X-Signature
		sigHex := r.Header.Get("X-Signature")
		if sigHex == "" {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "missing X-Signature header",
			})
			return
		}

		body, req, err := parseTransferBody(r)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"error": "failed to read request body"})
			return
		}

		// Candidate signatures: canonical (ts:nonce:body), newline canonical (ts\nnonce\nbody), or body
		sigBytes, err := hex.DecodeString(sigHex)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{"error": "invalid hex in X-Signature"})
			return
		}

		c1Hex := ComputeCanonicalHMAC(s.GetHMACSecret(), ts, nonce, body)
		c2Hex := ComputeHMAC(s.GetHMACSecret(), []byte(fmt.Sprintf("%d\n%s\n%s", ts, nonce, string(body))))
		c3Hex := ComputeHMAC(s.GetHMACSecret(), body)

		c1Bytes, _ := hex.DecodeString(c1Hex)
		c2Bytes, _ := hex.DecodeString(c2Hex)
		c3Bytes, _ := hex.DecodeString(c3Hex)

		validSig := hmac.Equal(sigBytes, c1Bytes) || hmac.Equal(sigBytes, c2Bytes) || hmac.Equal(sigBytes, c3Bytes)
		if !validSig {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "invalid HMAC signature",
			})
			return
		}

		// 4. Check replay cache for nonce
		if err := s.RecordNonce(nonce, time.Unix(ts, 0)); err != nil {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]any{
				"error": "replay detected: nonce has already been used",
				"nonce": nonce,
			})
			return
		}

		// 5. Deduct balance with overdraft prevention
		newBalance, err := s.DeductV1(req.Amount)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error":   err.Error(),
				"balance": s.GetBalance(),
			})
			return
		}

		json.NewEncoder(w).Encode(map[string]any{
			"status":    "transferred",
			"recipient": req.Recipient,
			"amount":    req.Amount,
			"balance":   newBalance,
			"timestamp": ts,
			"nonce":     nonce,
		})
	})

	// ── FLAW 2: PIN VERIFICATION TIMING LEAK (V0) ───────────────────
	mux.HandleFunc("GET /v0/api/vault/verify-pin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"endpoint":    "/v0/api/vault/verify-pin",
			"description": "Vulnerable PIN verification endpoint: byte-by-byte comparison leaks execution timing.",
		})
	})

	mux.HandleFunc("POST /v0/api/vault/verify-pin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		pin, err := parsePin(r)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"error": "missing pin"})
			return
		}

		start := time.Now()
		match := naiveComparePIN(pin, s.GetPIN())
		elapsedMs := float64(time.Since(start).Microseconds()) / 1000.0

		if match {
			json.NewEncoder(w).Encode(map[string]any{
				"valid":                  true,
				"elapsed_ms":             elapsedMs,
				"flag":                   FlagTiming,
				"message":                "PIN verified successfully! Byte-by-byte comparison timing leak exploited.",
			})
			return
		}

		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]any{
			"valid":      false,
			"elapsed_ms": elapsedMs,
			"error":      "invalid PIN",
		})
	})

	// ── FLAW 2 HARDENED: CONSTANT TIME PIN VERIFICATION (V1) ────────
	mux.HandleFunc("GET /v1/api/vault/verify-pin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"endpoint":    "/v1/api/vault/verify-pin",
			"description": "Hardened PIN verification endpoint: uses subtle.ConstantTimeCompare.",
		})
	})

	mux.HandleFunc("POST /v1/api/vault/verify-pin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		pin, err := parsePin(r)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"error": "missing pin"})
			return
		}

		start := time.Now()
		match := subtle.ConstantTimeCompare([]byte(pin), []byte(s.GetPIN())) == 1
		elapsedMs := float64(time.Since(start).Microseconds()) / 1000.0

		if match {
			json.NewEncoder(w).Encode(map[string]any{
				"valid":      true,
				"elapsed_ms": elapsedMs,
				"message":    "PIN verified successfully using subtle.ConstantTimeCompare in constant time.",
			})
			return
		}

		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]any{
			"valid":      false,
			"elapsed_ms": elapsedMs,
			"error":      "invalid PIN",
		})
	})

	return mux
}
