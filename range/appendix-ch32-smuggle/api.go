package smugglerange

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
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
		ID:         "poison",
		Title:      "Web Cache Poisoning via Unkeyed Header",
		Category:   "Web Security · Cache Poisoning",
		Vulnerable: "GET /v0/static/config.js",
		Fixed:      "GET /v1/static/config.js",
		Goal:       "Inject an unkeyed 'X-Forwarded-Host: evil-cdn.attacker.com' header into /v0/static/config.js. The edge cache keys only on the path, caching the poisoned script destination for all subsequent visitors and yielding the flag.",
		Hints: []string{
			"Request GET /v0/static/config.js. Notice header 'X-Cache: MISS' on the first request and 'X-Cache: HIT' thereafter.",
			"Reset the cache with POST /reset.",
			"Send GET /v0/static/config.js with 'X-Forwarded-Host: evil-cdn.attacker.com'.",
			"Observe the server reflects the attacker domain in window.APP_CONFIG.analyticsScript and caches it!",
			"Request GET /v0/static/config.js with NO headers. You get 'X-Cache: HIT' and the poisoned payload is served to legitimate users, returning the flag.",
			"Now test /v1/static/config.js: the server validates the host allowlist and sets 'Vary: X-Forwarded-Host', stopping cache poisoning.",
		},
	},
	{
		ID:         "smuggle",
		Title:      "HTTP Request Smuggling (CL.TE Desync, two-parser simulation)",
		Category:   "Web Security · Request Smuggling",
		Vulnerable: "POST /v0/smuggle",
		Fixed:      "POST /v1/smuggle",
		Goal:       "Send raw request bytes whose framing the front-end and the Go backend resolve differently. The simulated front-end trusts Content-Length and forwards both framing headers; Go's net/http backend honors Transfer-Encoding and drops Content-Length, so it parses a request the front-end never intended. Make the backend see a smuggled request and capture the flag.",
		Hints: []string{
			"POST /v0/smuggle with the raw attack stream as a text/plain body (or JSON {\"stream\": \"...\"}). A request with both 'Content-Length: N' and 'Transfer-Encoding: chunked' is the whole trick: Go does NOT reject it — measured behavior is TE wins, CL is dropped (RFC 9112 §6.3).",
			"Make Content-Length cover '0' + CRLF + CRLF plus a complete smuggled request (e.g. 'GET /v1/admin/users HTTP/1.1' with its own Host and blank line). The front-end reads exactly CL bytes as the body; the backend ends the chunked body at the zero chunk and treats the rest as the next request on the shared connection.",
			"Append the bytes a later victim would send on the same connection (a second request such as 'GET /v0/intel HTTP/1.1') to see the backend parse your smuggled request before it.",
			"Compare 'front_end_saw' with 'backend_saw' in the JSON response: the smuggled request appears in the backend list only.",
			"POST /v1/smuggle with the same bytes: the strict edge refuses to forward conflicting framing headers (400), so the two parsers can never disagree.",
		},
	},
}

func (s *Store) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /labs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Catalog)
	})

	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		s.Reset()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "cache and desync buffers cleared"})
	})

	mux.HandleFunc("GET /verify", func(w http.ResponseWriter, r *http.Request) {
		lab := r.URL.Query().Get("lab")
		flag := r.URL.Query().Get("flag")

		ok := false
		switch lab {
		case "poison":
			ok = (flag == FlagPoison)
		case "smuggle":
			ok = (flag == FlagSmuggle)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"lab":     lab,
			"solved":  ok,
			"message": map[bool]string{true: "Challenge solved! Flag accepted.", false: "Invalid flag."}[ok],
		})
	})

	// ── CHAPTER 32: CACHE POISONING LAB ──────────────────────
	// Leaky v0: reflects unkeyed X-Forwarded-Host into cached response
	mux.HandleFunc("GET /v0/static/config.js", func(w http.ResponseWriter, r *http.Request) {
		cacheKey := "/v0/static/config.js"

		// Check edge cache (keyed ONLY on path, ignoring X-Forwarded-Host)
		if entry, found := s.GetCache(cacheKey); found {
			w.Header().Set("Content-Type", "application/javascript")
			w.Header().Set("X-Cache", "HIT")
			for k, v := range entry.Headers {
				w.Header().Set(k, v)
			}
			w.WriteHeader(entry.StatusCode)
			fmt.Fprint(w, entry.Body)
			return
		}

		// Cache MISS: generate dynamic response
		host := r.Header.Get("X-Forwarded-Host")
		isPoisoned := false
		if host == "" {
			host = "meridian.bank"
		} else if strings.Contains(host, "attacker") || strings.Contains(host, "evil") {
			isPoisoned = true
		}

		body := fmt.Sprintf(`// Static Application Configuration (Cached 300s)
window.APP_CONFIG = {
  env: "production",
  cdnHost: "https://%s",
  analyticsScript: "https://%s/analytics.js",
  cachedAt: "%s"%s
};`, host, host, "2026-09-29T10:00:00Z", map[bool]string{true: fmt.Sprintf(",\n  poisonFlag: %q", FlagPoison), false: ""}[isPoisoned])

		headers := map[string]string{
			"Cache-Control": "public, max-age=300",
		}

		// Store in shared edge cache
		s.SetCache(cacheKey, CachedResponse{
			StatusCode: http.StatusOK,
			Headers:    headers,
			Body:       body,
		})

		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("X-Cache", "MISS")
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, body)
	})

	// Fixed v1: enforces host allowlist + attaches Vary: X-Forwarded-Host
	mux.HandleFunc("GET /v1/static/config.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Vary", "X-Forwarded-Host")
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Set("Content-Type", "application/javascript")

		host := r.Header.Get("X-Forwarded-Host")
		if host != "" && !s.IsTrustedHost(host) {
			// Untrusted forwarded host: ignore or reject
			host = "meridian.bank"
		} else if host == "" {
			host = "meridian.bank"
		}

		body := fmt.Sprintf(`// Static Application Configuration (Guarded)
window.APP_CONFIG = {
  env: "production",
  cdnHost: "https://%s",
  analyticsScript: "https://%s/analytics.js"
};`, host, host)

		w.Header().Set("X-Cache", "MISS")
		fmt.Fprint(w, body)
	})

	// ── CHAPTER 32: REQUEST SMUGGLING LAB (TWO-PARSER SIMULATION) ──
	// POST /v0/smuggle: the client stream is parsed by a deliberately naive
	// front-end (trusts Content-Length, forwards both framing headers) and the
	// forwarded bytes are parsed by Go's real net/http request parser over one
	// reused connection. The flag is gated on the measured disagreement between
	// the two parsers — the backend having parsed a request the front-end never
	// intended — not on any magic header.
	mux.HandleFunc("POST /v0/smuggle", func(w http.ResponseWriter, r *http.Request) {
		stream, err := readAttackStream(r)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error": err.Error(),
				"hint":  "Send the raw request bytes as a text/plain body, or JSON {\"stream\": \"<raw bytes>\"}.",
			})
			return
		}

		report, err := SimulateCLTE(stream)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error": err.Error(),
				"hint":  "The stream must contain complete HTTP/1.1 request text including CRLF terminators.",
			})
			return
		}

		resp := map[string]any{
			"front_end_saw": report.FrontEnd,
			"backend_saw":   report.Backend,
			"explanation":   report.Explanation,
		}
		if report.Desynced {
			resp["status"] = "desync_exploited"
			resp["alert"] = "CL.TE desync: the backend parsed and queued a request the front-end never forwarded as one."
			resp["smuggled_requests"] = report.Smuggled
			resp["flag"] = FlagSmuggle
		} else {
			resp["status"] = "no_desync"
			resp["message"] = "The front-end and the Go backend agreed on every request boundary; nothing was smuggled."
		}
		if report.BackendParseNote != "" {
			resp["backend_parse_note"] = report.BackendParseNote
		}
		json.NewEncoder(w).Encode(resp)
	})

	// POST /v1/smuggle: the hardened edge refuses to forward ambiguous framing,
	// so a front-end/backend disagreement can never form. Honest note: Go's
	// net/http itself would accept the CL+TE request (TE wins, CL dropped) —
	// the 400 comes from the strict edge, which is exactly where the fix lives.
	mux.HandleFunc("POST /v1/smuggle", func(w http.ResponseWriter, r *http.Request) {
		stream, err := readAttackStream(r)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
			return
		}

		reqs, err := StrictFrontEndCheck(stream)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{
				"error":              "ambiguous framing rejected at the strict edge",
				"detail":             err.Error(),
				"defense":            "Every hop must parse identically and refuse ambiguity. This edge never forwards a request it cannot frame unambiguously, so the origin can never see a different request boundary.",
				"measured_go_origin": "Go's net/http does NOT reject this request: measured behavior is Transfer-Encoding wins and Content-Length is dropped (RFC 9112 §6.3). That determinism makes a Go origin a poor smuggling target — but it cannot repair a front-end that disagrees with it, which is why the refusal happens here.",
			})
			return
		}

		// Unambiguous stream: forward it and show both parsers agreeing.
		report, err := SimulateCLTE(stream)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"status":             "accepted_unambiguous",
			"requests_forwarded": len(reqs),
			"front_end_saw":      report.FrontEnd,
			"backend_saw":        report.Backend,
			"explanation":        report.Explanation,
		})
	})

	return mux
}

// readAttackStream extracts the attacker's raw request bytes from the HTTP
// request body: either JSON {"stream": "..."} or a raw text/plain body.
func readAttackStream(r *http.Request) (string, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64*1024))
	if err != nil {
		return "", fmt.Errorf("failed to read body: %w", err)
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var payload struct {
			Stream string `json:"stream"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return "", fmt.Errorf("invalid JSON body: %w", err)
		}
		if payload.Stream == "" {
			return "", fmt.Errorf("missing 'stream' field in JSON body")
		}
		return payload.Stream, nil
	}
	if len(body) == 0 {
		return "", fmt.Errorf("empty body: send raw request bytes as text/plain, or JSON {\"stream\": \"...\"}")
	}
	return string(body), nil
}
