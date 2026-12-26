package tlsprintrange

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
)

// LabInfo provides descriptive metadata for catalog challenges.
type LabInfo struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Category   string   `json:"category"`
	Vulnerable string   `json:"vulnerable_endpoint"`
	Fixed      string   `json:"fixed_endpoint"`
	Goal       string   `json:"goal"`
	Hints      []string `json:"hints"`
}

// Catalog lists the challenges hosted by this practice range.
var Catalog = []LabInfo{
	{
		ID:         "naive_ua",
		Title:      "Naive User-Agent Bot Gate Bypass",
		Category:   "Appendix · TLS Fingerprinting & Impersonation",
		Vulnerable: "GET /v0/api/intel",
		Fixed:      "GET /v1/api/intel",
		Goal:       "The legacy threat feed endpoint inspects only the User-Agent HTTP header. Bypass the filter by spoofing a modern Chrome User-Agent and capture FlagNaiveUA.",
		Hints: []string{
			"Send GET /v0/api/intel with standard Go-http-client and note the 403 Bot Detected response.",
			"Override the User-Agent header with a modern browser string containing 'Chrome/'.",
			"Observe that the naive gate trusts the spoofed header and leaks FlagNaiveUA.",
			"Verify the captured flag via GET /verify?lab=naive_ua&flag=...",
		},
	},
	{
		ID:         "ja3",
		Title:      "Deep JA3 / TLS Fingerprint Gate (trusted-proxy model)",
		Category:   "Appendix · TLS Fingerprinting & Impersonation",
		Vulnerable: "GET /v1/api/intel",
		Fixed:      "GET /v1/api/intel",
		Goal:       "The hardened threat feed trusts a JA3 assertion only when it arrives from the TLS-terminating edge over the authenticated proxy->origin channel (X-Edge-Auth shared secret), for a fingerprint on the Chrome allowlist. Prove that a client cannot smuggle its own fingerprint header past the gate, then replay the edge's authenticated assertion to extract FlagJA3.",
		Hints: []string{
			"Send GET /v1/api/intel claiming 'User-Agent: Chrome' using standard Go crypto/tls or curl.",
			"Add the allowlisted JA3 as X-Client-JA3 and watch it get rejected: without the X-Edge-Auth shared secret the origin treats the fingerprint as a client-supplied header, not an edge measurement.",
			"The simulated edge proxy proves its identity with 'X-Edge-Auth: <TLS_PROXY_SECRET>' (default: meridian-edge-dev-secret, see README). Complete the impersonation with the Chrome JA3 and the deep gate accepts.",
			"A wrong or absent secret is rejected even with the correct JA3; a non-allowlisted JA3 is rejected even with the correct secret.",
			"Verify the captured flag via GET /verify?lab=ja3&flag=...",
		},
	},
}

// RegisterRoutes registers the range HTTP handlers on the provided mux.
func RegisterRoutes(mux *http.ServeMux, s *Store) *http.ServeMux {
	// Diagnostic catalog endpoint
	mux.HandleFunc("GET /labs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Catalog)
	})

	// State reset endpoint
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		s.Reset()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "reset",
			"message": "Threat intelligence cache and recorded TLS client fingerprints reset",
		})
	})

	// Flag verification endpoint
	mux.HandleFunc("GET /verify", func(w http.ResponseWriter, r *http.Request) {
		lab := r.URL.Query().Get("lab")
		flag := r.URL.Query().Get("flag")

		w.Header().Set("Content-Type", "application/json")

		if flag == FlagNaiveUA {
			json.NewEncoder(w).Encode(map[string]any{
				"lab":     "naive_ua",
				"solved":  true,
				"message": "Challenge solved! Naive User-Agent spoofing bypassed the superficial bot gate.",
			})
			return
		}

		if flag == FlagJA3 {
			json.NewEncoder(w).Encode(map[string]any{
				"lab":     "ja3",
				"solved":  true,
				"message": "Challenge solved! TLS JA3 browser fingerprint impersonation validated.",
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

	// ── CHAPTER 22 FLAW 1: NAIVE USER-AGENT BOT GATE ──
	// GET /v0/api/intel: inspects only the User-Agent header.
	// If User-Agent contains Chrome/, passes and leaks FlagNaiveUA.
	// If it is Go-http-client, rejects with 403 Bot Detected (User-Agent).
	mux.HandleFunc("GET /v0/api/intel", func(w http.ResponseWriter, r *http.Request) {
		ua := r.Header.Get("User-Agent")

		if strings.Contains(ua, "Go-http-client") || !strings.Contains(ua, "Chrome/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]any{
				"error":   "403 Bot Detected (User-Agent)",
				"message": "Automated client detected via User-Agent header inspection",
				"gate":    "v0_naive_user_agent",
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"status":     "success",
			"gate":       "v0_naive_user_agent",
			"feed":       "Threat Intelligence Feed v0",
			"user_agent": ua,
			"indicators": s.GetFeed(),
			"flag":       FlagNaiveUA,
			"message":    "Access granted: User-Agent contains Chrome/. Superficial bot gate bypassed!",
		})
	})

	// ── CHAPTER 22 FLAW 2: DEEP JA3 / TLS FINGERPRINT GATE (TRUSTED-PROXY MODEL) ──
	// GET /v1/api/intel: this origin does not parse TLS itself. In production a
	// TLS-terminating edge (CDN / nginx with a JA3 module) computes the JA3 from
	// the ClientHello and injects it over the proxy->origin channel together with
	// the X-Edge-Auth shared secret. The origin accepts the asserted fingerprint
	// only when that secret proves the assertion came from the edge, and only when
	// the asserted JA3 is on the browser allowlist. A client that talks to the
	// origin directly cannot vouch for its own fingerprint: the header is
	// rejected unless it arrives with the trusted-origin proof.
	// The range simulates the header injection because crypto/tls does not expose
	// the raw ClientHello byte layout needed to compute a JA3 in-process.
	mux.HandleFunc("GET /v1/api/intel", func(w http.ResponseWriter, r *http.Request) {
		ua := r.Header.Get("User-Agent")

		// 1. Initial User-Agent check
		if strings.Contains(ua, "Go-http-client") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]any{
				"error":   "403 Bot Detected (User-Agent)",
				"message": "Automated Go client detected via User-Agent header",
				"gate":    "v1_deep_tls_fingerprint",
			})
			return
		}

		if !strings.Contains(ua, "Chrome") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]any{
				"error":   "403 Bot Detected (User-Agent: Chrome required)",
				"message": "This endpoint requires an interactive browser user agent",
				"gate":    "v1_deep_tls_fingerprint",
			})
			return
		}

		// 2. The client claims to be Chrome. An origin inside the trusted network
		// cannot inspect the TLS ClientHello itself, so it relies on a
		// TLS-terminating edge that computes the JA3 and injects it as a header.
		// That assertion is only trusted when it arrives over the proxy->origin
		// channel, proven by the shared secret in X-Edge-Auth. A client talking to
		// the origin directly cannot vouch for its own fingerprint.
		edgeSecret := r.Header.Get(ProxySecretHeader)
		headerJA3 := r.Header.Get(FingerprintHeader)
		if headerJA3 == "" {
			headerJA3 = r.Header.Get("X-TLS-JA3") // legacy header name, same trust rules
		}

		trustedOrigin := edgeSecret != "" &&
			subtle.ConstantTimeCompare([]byte(edgeSecret), []byte(s.ProxySecret())) == 1

		if !trustedOrigin {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]any{
				"error":   "403 Bot Detected (untrusted fingerprint assertion: no proof the edge proxy computed it)",
				"message": "X-Edge-Auth proof is missing or invalid. A fingerprint header supplied by the client itself is ignored.",
				"gate":    "v1_deep_tls_fingerprint",
			})
			return
		}

		// The assertion is authenticated: check the asserted JA3 against the
		// browser allowlist. A Go TLS client or curl reaching the edge would
		// produce a different fingerprint on the wire and fail here.
		if headerJA3 != TargetChromeJA3 && headerJA3 != TargetChromeJA3Hash {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]any{
				"error":                "403 Bot Detected (TLS Fingerprint Mismatch)",
				"message":              "The trusted edge asserts a non-browser JA3 for this connection; it is not on the Chrome allowlist.",
				"asserted_fingerprint": headerJA3,
				"gate":                 "v1_deep_tls_fingerprint",
			})
			return
		}

		// TLS Fingerprint assertion validated (trusted edge + allowlisted JA3).
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"status":              "success",
			"gate":                "v1_deep_tls_fingerprint",
			"feed":                "Threat Intelligence Feed v1 (Hardened)",
			"user_agent":          ua,
			"fingerprint_matched": TargetChromeJA3,
			"fingerprint_source":  "trusted edge proxy assertion (authenticated with X-Edge-Auth)",
			"indicators":          s.GetFeed(),
			"flag":                FlagJA3,
			"message":             "Trusted edge asserted an allowlisted browser JA3. Access granted.",
		})
	})

	return mux
}
