package headersrange

import (
	"encoding/json"
	"fmt"
	"html"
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
		ID:         "clickjacking",
		Title:      "Clickjacking & Missing Frame Protection",
		Category:   "Web Platform · HTTP Response Headers",
		Vulnerable: "GET /v0/portal",
		Fixed:      "GET /v1/portal",
		Goal:       "The banking fund transfer portal lacks framing restrictions (no X-Frame-Options or CSP frame-ancestors). Render it inside an untrusted iframe (Sec-Fetch-Dest: iframe) and capture the flag — it is revealed only when the portal is actually framed, never on a plain visit.",
		Hints: []string{
			"Send GET /v0/portal and inspect the response headers. Note that neither X-Frame-Options nor frame-ancestors are present.",
			"Send the same request with 'Sec-Fetch-Dest: iframe' (what a real embedded iframe sends) or an attacker Referer. Only then does the framed page leak the flag.",
			"A plain, unframed GET returns the page without the flag: the vulnerability is the framing context, not the URL.",
			"POST /v0/portal/transfer with the framing headers simulates the clickjacked one-click transfer and returns the flag.",
			"Now request GET /v1/portal: observe 'X-Frame-Options: DENY' and 'Content-Security-Policy: frame-ancestors 'none'' — a framed request gets 403 and never renders.",
		},
	},
	{
		ID:         "csp",
		Title:      "Permissive CSP with unsafe-inline & Missing HSTS/Nosniff",
		Category:   "Web Platform · HTTP Response Headers",
		Vulnerable: "GET /v0/app & /v0/app/browse",
		Fixed:      "GET /v1/app & /v1/app/browse",
		Goal:       "The banking application uses a flawed CSP policy ('script-src 'self' 'unsafe-inline' https:') and lacks HSTS and X-Content-Type-Options: nosniff. Inject a script with ?inject= and have the simulated browser (/v0/app/browse) actually execute it under the policy to extract the flag.",
		Hints: []string{
			"Send GET /v0/app and examine the response headers. Notice Content-Security-Policy includes 'unsafe-inline'.",
			"Observe that Strict-Transport-Security and X-Content-Type-Options: nosniff are entirely missing.",
			"The flag is no longer printed into the page source. It appears only in /v0/app/browse?inject=<script>steal()</script>, which runs a simulated CSP-enforcing browser: the reflected inline script executes under 'unsafe-inline' and the flag is exfiltrated.",
			"Test GET /v1/app/browse?inject=<script>steal()</script>: the injected script carries no nonce, a nonce in the directive disables 'unsafe-inline', and the script is reported as blocked — no flag.",
			"The v1 nonce is single-use and pruned: the script bound to the nonce executes exactly once, replaying it (or a stolen nonce in a later page) is blocked.",
		},
	},
}

// v0AppCSP is the deliberately permissive policy: 'unsafe-inline' allows any
// reflected script to execute.
const v0AppCSP = "default-src 'self'; script-src 'self' 'unsafe-inline' https:; style-src 'self' 'unsafe-inline'"

// v1AppHSTS is the hardened transport policy.
const v1AppHSTS = "max-age=31536000; includeSubDomains; preload"

func wantsJSON(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	format := r.URL.Query().Get("format")
	return strings.Contains(accept, "application/json") || format == "json"
}

// framedRequest reports whether the request carries the signals a browser sends
// when the page is rendered inside an untrusted iframe. A real embedded iframe
// sends Sec-Fetch-Dest: iframe; the attacker Referer is kept as a fallback for
// older clients. There is no query-parameter override: the framing context must
// actually be present for the clickjacking flag.
func framedRequest(r *http.Request) bool {
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Dest"), "iframe") {
		return true
	}
	ref := r.Header.Get("Referer")
	return strings.Contains(ref, "evil") || strings.Contains(ref, "attacker")
}

func queryInject(r *http.Request) string {
	if inject := r.URL.Query().Get("inject"); inject != "" {
		return inject
	}
	return r.URL.Query().Get("q")
}

// renderedPage is a fully rendered response: headers plus body. Handlers write
// it to the wire; the simulated browser consumes it directly.
type renderedPage struct {
	contentType string
	csp         string
	hsts        string
	nosniff     string
	body        string
}

func (p renderedPage) write(w http.ResponseWriter) {
	w.Header().Set("Content-Type", p.contentType)
	if p.csp != "" {
		w.Header().Set("Content-Security-Policy", p.csp)
	}
	if p.hsts != "" {
		w.Header().Set("Strict-Transport-Security", p.hsts)
	}
	if p.nosniff != "" {
		w.Header().Set("X-Content-Type-Options", p.nosniff)
	}
	fmt.Fprint(w, p.body)
}

// v0AppPage renders the vulnerable application. The reflection is deliberately
// unescaped and the permissive CSP lets any inline script execute. The flag is
// NOT part of the page: only the simulated browser reveals it when an injected
// script actually runs.
func v0AppPage(inject string) renderedPage {
	greeting := "Welcome, Valued Customer."
	if inject != "" {
		// Flaw: unescaped reflection combined with 'unsafe-inline' CSP.
		greeting = fmt.Sprintf("Search results for: <span class=\"reflected\">%s</span>", inject)
	}

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Meridian Banking Web App</title>
  <style>
    body { font-family: sans-serif; background: #0f172a; color: #f8fafc; padding: 2rem; }
    .box { max-width: 600px; margin: 0 auto; background: #1e293b; padding: 2rem; border-radius: 8px; }
    .reflected { color: #f59e0b; font-weight: bold; }
  </style>
</head>
<body>
  <div class="box">
    <h1>Meridian Banking Dashboard</h1>
    <div>%s</div>
    <script>
      // Legitimate inline app bootstrap. The policy allows ANY inline script
      // ('unsafe-inline'), which is the vulnerability.
      initMeridianSession();
    </script>
    <div style="margin-top: 1rem; color: #94a3b8; font-size: 0.85rem;">
      CSP Policy: script-src 'self' 'unsafe-inline' https: | Missing HSTS | Missing X-Content-Type-Options
    </div>
  </div>
</body>
</html>`, greeting)

	return renderedPage{
		contentType: "text/html; charset=utf-8",
		csp:         v0AppCSP,
		body:        body,
	}
}

// v1AppPage renders the hardened application: escaped reflection, strict nonce
// CSP (no 'https:' source, no 'unsafe-inline'), HSTS and nosniff. The nonce is
// registered in the store as single-use.
func v1AppPage(s *Store, inject string) renderedPage {
	nonce := s.GenerateNonce()

	safeGreeting := "Welcome, Valued Customer."
	if inject != "" {
		safeGreeting = fmt.Sprintf("Search results for: <span class=\"reflected\">%s</span>", html.EscapeString(inject))
	}

	csp := fmt.Sprintf("default-src 'self'; script-src 'self' 'nonce-%s'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'", nonce)

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Meridian Banking Web App (Hardened)</title>
  <style>
    body { font-family: sans-serif; background: #0f172a; color: #f8fafc; padding: 2rem; }
    .box { max-width: 600px; margin: 0 auto; background: #1e293b; padding: 2rem; border-radius: 8px; }
  </style>
</head>
<body>
  <div class="box">
    <h1>Meridian Banking Dashboard (Secured)</h1>
    <div>%s</div>
    <script nonce="%s">
      // Validated inline script bound to a dynamic, single-use cryptographic nonce.
      initMeridianSession();
    </script>
    <div style="margin-top: 1rem; color: #34d399; font-size: 0.85rem;">
      Protected: Strict Nonce CSP | HSTS Enabled | X-Content-Type-Options: nosniff
    </div>
  </div>
</body>
</html>`, safeGreeting, nonce)

	return renderedPage{
		contentType: "text/html; charset=utf-8",
		csp:         csp,
		hsts:        v1AppHSTS,
		nosniff:     "nosniff",
		body:        body,
	}
}

func RegisterRoutes(mux *http.ServeMux, s *Store) *http.ServeMux {
	// Diagnostic catalog endpoint
	mux.HandleFunc("GET /labs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Catalog)
	})

	// Reset endpoint
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		s.Reset()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "reset",
			"message": "Banking portal and CSP sessions reset to default state",
		})
	})

	// Flag verification endpoint
	mux.HandleFunc("GET /verify", func(w http.ResponseWriter, r *http.Request) {
		lab := r.URL.Query().Get("lab")
		flag := r.URL.Query().Get("flag")

		w.Header().Set("Content-Type", "application/json")

		if flag == FlagClickjacking {
			json.NewEncoder(w).Encode(map[string]any{
				"lab":     "clickjacking",
				"solved":  true,
				"message": "Challenge solved! Missing X-Frame-Options and frame-ancestors enabled clickjacking transfer exploit.",
			})
			return
		}

		if flag == FlagCSP {
			json.NewEncoder(w).Encode(map[string]any{
				"lab":     "csp",
				"solved":  true,
				"message": "Challenge solved! Leaky CSP with unsafe-inline allowed script injection; HSTS and nosniff were missing.",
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

	// ── CHAPTER 34 FLAW 1: CLICKJACKING & MISSING FRAME PROTECTION ──
	// Vulnerable v0: completely omits X-Frame-Options and frame-ancestors CSP.
	// The flag is revealed only in a framing context (Sec-Fetch-Dest: iframe or
	// an attacker Referer) — a plain visit is not the exploit.
	mux.HandleFunc("GET /v0/portal", func(w http.ResponseWriter, r *http.Request) {
		user := s.GetUser()
		isFramed := framedRequest(r)

		if wantsJSON(r) {
			w.Header().Set("Content-Type", "application/json")
			resp := map[string]any{
				"portal":             "Meridian Bank One-Click Wire Transfer Portal",
				"user":               user.Name,
				"account":            user.AccountNumber,
				"balance":            user.Balance,
				"x_frame_options":    nil,
				"csp_frame_ancestor": nil,
				"framing_allowed":    true,
				"security_tag":       "Framing Protection: NONE",
				"vulnerability":      "The portal renders inside untrusted iframes; the exploit is the framing context itself.",
			}
			if isFramed {
				resp["framing_context"] = "Embedded inside an untrusted iframe (Sec-Fetch-Dest: iframe / attacker Referer)"
				resp["alert"] = "Clickjacking live: the portal rendered inside an untrusted frame."
				resp["flag"] = FlagClickjacking
			} else {
				resp["message"] = "Not framed. The portal is frameable, but the clickjacking exploit — and its flag — requires an actual framing context: send 'Sec-Fetch-Dest: iframe' or an attacker Referer."
			}
			json.NewEncoder(w).Encode(resp)
			return
		}

		// HTML portal rendering. Intentionally NO X-Frame-Options or
		// Content-Security-Policy frame-ancestors headers.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		transferFlagInput := ""
		flagLeak := `<div class="security-tag" style="margin-top:1rem;background:#f59e0b22;color:#f59e0b;">Not framed: this page is frameable, but the clickjacking flag appears only when it is rendered inside an untrusted frame (Sec-Fetch-Dest: iframe).</div>`
		if isFramed {
			transferFlagInput = fmt.Sprintf(`<input type="hidden" name="transfer_flag" value="%s">`, FlagClickjacking)
			flagLeak = fmt.Sprintf(`<div class="flag-leak" id="portal-flag">Leaked Portal Token: %s</div>`, FlagClickjacking)
		}

		htmlContent := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Meridian Bank - One-Click Wire Transfer</title>
  <style>
    body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #0f172a; color: #f8fafc; padding: 2rem; }
    .card { max-width: 520px; margin: 0 auto; background: #1e293b; border-radius: 12px; padding: 2rem; border: 1px solid #334155; box-shadow: 0 10px 25px rgba(0,0,0,0.5); }
    h1 { font-size: 1.4rem; color: #38bdf8; margin-top: 0; }
    .balance-box { background: #0f172a; padding: 1rem; border-radius: 8px; margin: 1rem 0; }
    .btn-transfer { display: block; width: 100%%; padding: 0.9rem; background: #0284c7; color: white; border: none; border-radius: 6px; font-size: 1rem; font-weight: 600; cursor: pointer; }
    .btn-transfer:hover { background: #0369a1; }
    .security-tag { display: inline-block; padding: 0.25rem 0.5rem; background: #ef444422; color: #ef4444; border-radius: 4px; font-size: 0.8rem; margin-bottom: 1rem; }
    .flag-leak { margin-top: 1rem; padding: 0.75rem; background: #10b98122; border: 1px solid #10b98144; border-radius: 6px; font-family: monospace; color: #34d399; word-break: break-all; }
  </style>
</head>
<body>
  <div class="card">
    <div class="security-tag">Framing Protection: NONE (Vulnerable to Clickjacking)</div>
    <h1>Meridian Bank Transfer Portal</h1>
    <div class="balance-box">
      <div>Account Holder: <strong>%s</strong></div>
      <div>Available Balance: <strong>%s</strong></div>
    </div>
    <form action="/v0/portal/transfer" method="POST">
      <input type="hidden" name="to_account" value="attacker_wire_6201">
      <input type="hidden" name="amount" value="$10,000.00">
      %s
      <button type="submit" class="btn-transfer" id="authorize-btn">Authorize $10,000.00 Instant Transfer</button>
    </form>
    %s
  </div>
</body>
</html>`, user.Name, user.Balance, transferFlagInput, flagLeak)

		fmt.Fprint(w, htmlContent)
	})

	// Transfer action for the clickjacking simulation: the clickjacked submit
	// only exists inside the attacker's iframe, so a genuine request carries the
	// framing signals. Without them there is no exploit and no flag.
	mux.HandleFunc("POST /v0/portal/transfer", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !framedRequest(r) {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]any{
				"error":   "not_framed",
				"message": "No framing context. A real clickjacking POST is submitted from inside the attacker's iframe and carries Sec-Fetch-Dest: iframe (or an attacker Referer); the flag is only for the clickjacked transfer.",
			})
			return
		}

		toAccount := r.FormValue("to_account")
		if toAccount == "" {
			toAccount = "attacker_wire_6201"
		}
		amount := r.FormValue("amount")
		if amount == "" {
			amount = "$10,000.00"
		}
		tx := s.RecordTransfer(toAccount, amount)

		json.NewEncoder(w).Encode(map[string]any{
			"status":      "transfer_completed",
			"transaction": tx,
			"alert":       "Clickjacking successful: unconfirmed one-click transfer executed!",
			"flag":        FlagClickjacking,
		})
	})

	// Fixed v1: enforces X-Frame-Options: DENY and CSP frame-ancestors 'none'.
	mux.HandleFunc("GET /v1/portal", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")

		if framedRequest(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]any{
				"error":   "framing_forbidden",
				"defense": "X-Frame-Options: DENY and Content-Security-Policy: frame-ancestors 'none' strictly block iframe rendering",
				"detail":  "Modern browsers drop the frame rendering context, defeating clickjacking UI redressing.",
			})
			return
		}

		user := s.GetUser()
		if wantsJSON(r) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{
				"portal":             "Meridian Bank One-Click Wire Transfer Portal (Secured)",
				"user":               user.Name,
				"x_frame_options":    "DENY",
				"csp_frame_ancestor": "frame-ancestors 'none'",
				"defense":            "Anti-framing headers successfully active.",
			})
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		htmlContent := `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Meridian Bank - One-Click Wire Transfer (Secured)</title>
  <style>
    body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #0f172a; color: #f8fafc; padding: 2rem; }
    .card { max-width: 520px; margin: 0 auto; background: #1e293b; border-radius: 12px; padding: 2rem; border: 1px solid #334155; }
    .security-tag { display: inline-block; padding: 0.25rem 0.5rem; background: #10b98122; color: #10b981; border-radius: 4px; font-size: 0.8rem; margin-bottom: 1rem; }
  </style>
</head>
<body>
  <div class="card">
    <div class="security-tag">Protected: X-Frame-Options: DENY & CSP frame-ancestors 'none'</div>
    <h1>Meridian Bank Transfer Portal (Hardened)</h1>
    <p>This portal enforces strict framing restrictions to prevent UI redressing and clickjacking.</p>
  </div>
</body>
</html>`
		fmt.Fprint(w, htmlContent)
	})

	// ── CHAPTER 34 FLAW 2: CSP, HSTS, AND MIME SNIFFING ──
	// Vulnerable v0: permissive CSP ('unsafe-inline') + missing HSTS + missing
	// nosniff. The flag is only revealed by the simulated browser when the
	// reflected script actually executes.
	mux.HandleFunc("GET /v0/app", func(w http.ResponseWriter, r *http.Request) {
		if wantsJSON(r) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{
				"app":     "Meridian Banking Application",
				"csp":     v0AppCSP,
				"hsts":    false,
				"nosniff": false,
				"note":    "The flag is not printed here. Ask the simulated browser to execute the injection: GET /v0/app/browse?inject=<script>steal()</script>.",
			})
			return
		}
		v0AppPage(queryInject(r)).write(w)
	})

	// Simulated browser for v0: parses the document it just fetched, applies
	// the response's CSP, and reports which scripts execute. The flag appears
	// only when an attacker-injected script actually ran.
	//
	// ?probe=<raw markup> is a browser-side test hook: it appends raw markup to
	// the simulated DOM to exercise the CSP layer alone (see the README). It is
	// not a server-side sink.
	mux.HandleFunc("GET /v0/app/browse", func(w http.ResponseWriter, r *http.Request) {
		inject := queryInject(r)
		probe := r.URL.Query().Get("probe")
		page := v0AppPage(inject)
		policy := ParseScriptPolicy(page.csp)
		report := EvaluateScripts(policy, page.body+probe, inject+"\n"+probe, s.ConsumeNonce)

		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"simulated_browser":        "CSP-enforcing browser model: fetches the page, reads the script-src directive, executes or blocks each <script>",
			"version":                  "v0",
			"target_url":               "/v0/app",
			"inject":                   inject,
			"csp":                      page.csp,
			"policy":                   report.Policy,
			"scripts":                  report.Scripts,
			"executed_count":           report.ExecutedCount,
			"blocked_count":            report.BlockedCount,
			"attacker_script_executed": report.AttackerScriptExecuted,
		}
		if probe != "" {
			resp["probe_note"] = "the probe is raw markup appended to the simulated DOM to exercise the CSP layer alone; it bypasses no server-side escaping"
		}
		if report.AttackerScriptExecuted {
			resp["alert"] = "Attacker-injected script executed under the deployed CSP; the simulated script read document.cookie."
			resp["exfiltrated"] = map[string]string{
				"cookie": "meridian_session=alice_9918204918",
				"flag":   FlagCSP,
			}
			resp["flag"] = FlagCSP
		} else {
			resp["message"] = "No attacker-controlled script executed under the deployed CSP."
		}
		json.NewEncoder(w).Encode(resp)
	})

	// Fixed v1: strict nonce-based CSP + HSTS + X-Content-Type-Options: nosniff.
	mux.HandleFunc("GET /v1/app", func(w http.ResponseWriter, r *http.Request) {
		page := v1AppPage(s, queryInject(r))
		if wantsJSON(r) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{
				"app":     "Meridian Banking Application (Hardened)",
				"csp":     page.csp,
				"hsts":    page.hsts,
				"nosniff": page.nosniff,
				"defense": "Strict nonce-based CSP blocks inline scripts without the nonce. HSTS enforces HTTPS. nosniff prevents MIME confusion.",
			})
			return
		}
		page.write(w)
	})

	// Simulated browser for v1: the injected script carries no nonce and a nonce
	// in the directive disables 'unsafe-inline', so it is blocked; the app's own
	// nonce-bound script executes once and consumes the nonce.
	//
	// ?probe=<raw markup> appends markup to the simulated DOM to exercise the
	// CSP layer alone; even then a nonce-less script is blocked and no flag is
	// revealed.
	mux.HandleFunc("GET /v1/app/browse", func(w http.ResponseWriter, r *http.Request) {
		inject := queryInject(r)
		probe := r.URL.Query().Get("probe")
		page := v1AppPage(s, inject)
		policy := ParseScriptPolicy(page.csp)
		report := EvaluateScripts(policy, page.body+probe, inject+"\n"+probe, s.ConsumeNonce)

		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"simulated_browser":        "CSP-enforcing browser model: fetches the page, reads the script-src directive, executes or blocks each <script>",
			"version":                  "v1",
			"target_url":               "/v1/app",
			"inject":                   inject,
			"csp":                      page.csp,
			"policy":                   report.Policy,
			"scripts":                  report.Scripts,
			"executed_count":           report.ExecutedCount,
			"blocked_count":            report.BlockedCount,
			"attacker_script_executed": report.AttackerScriptExecuted,
		}
		if probe != "" {
			resp["probe_note"] = "the probe is raw markup appended to the simulated DOM to exercise the CSP layer alone; no matching nonce means it cannot execute"
		}
		if report.AttackerScriptExecuted {
			resp["flag"] = FlagCSP
		} else {
			resp["message"] = "No attacker-controlled script executed under the deployed CSP."
		}
		json.NewEncoder(w).Encode(resp)
	})

	return mux
}

func (s *Store) Routes() http.Handler {
	mux := http.NewServeMux()
	return RegisterRoutes(mux, s)
}
