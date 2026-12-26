package headersrange

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func setupTestServer() (*httptest.Server, *Store) {
	s := NewStore()
	mux := http.NewServeMux()
	RegisterRoutes(mux, s)
	srv := httptest.NewServer(mux)
	return srv, s
}

// ── Chapter 34 Flaw 1: Missing X-Frame-Options & Clickjacking ─

func TestVulnerablePortalClickjackingGatedOnFramingContext(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	// 1. Unframed visit: page is frameable, but it must NOT leak the flag —
	// a plain GET is not the exploit.
	resp, err := http.Get(srv.URL + "/v0/portal")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200 OK, got %d", resp.StatusCode)
	}
	if xfo := resp.Header.Get("X-Frame-Options"); xfo != "" {
		t.Fatalf("expected no X-Frame-Options in v0, got %q", xfo)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); strings.Contains(csp, "frame-ancestors") {
		t.Fatalf("expected no frame-ancestors in v0 CSP, got %q", csp)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(bodyBytes), FlagClickjacking) {
		t.Fatalf("unframed v0 portal must not leak the flag: the framing context is the exploit")
	}

	// The old query-parameter override must not work any more.
	respMagic, err := http.Get(srv.URL + "/v0/portal?framed=true")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer respMagic.Body.Close()
	magicBody, _ := io.ReadAll(respMagic.Body)
	if strings.Contains(string(magicBody), FlagClickjacking) {
		t.Fatalf("?framed=true must not substitute for an actual framing context")
	}

	// 2. Unframed JSON diagnostics: no flag.
	respJSON, err := http.Get(srv.URL + "/v0/portal?format=json")
	if err != nil {
		t.Fatalf("failed to get json portal: %v", err)
	}
	defer respJSON.Body.Close()

	var data map[string]any
	if err := json.NewDecoder(respJSON.Body).Decode(&data); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}
	if data["flag"] != nil {
		t.Fatalf("unframed JSON must not contain the flag, got %v", data["flag"])
	}
	if data["framing_allowed"] != true {
		t.Fatalf("expected framing_allowed=true")
	}

	// 3. Framed visit (what a real embedded iframe sends): flag leaked in HTML.
	reqFrame, _ := http.NewRequest(http.MethodGet, srv.URL+"/v0/portal", nil)
	reqFrame.Header.Set("Sec-Fetch-Dest", "iframe")
	reqFrame.Header.Set("Referer", "https://attacker.evil/clickjack.html")
	respFrame, err := http.DefaultClient.Do(reqFrame)
	if err != nil {
		t.Fatalf("framed request failed: %v", err)
	}
	defer respFrame.Body.Close()

	frameBody, _ := io.ReadAll(respFrame.Body)
	if !strings.Contains(string(frameBody), FlagClickjacking) {
		t.Fatalf("expected framed portal to leak flag %s", FlagClickjacking)
	}

	// 4. Framed JSON diagnostics: flag present.
	reqFrameJSON, _ := http.NewRequest(http.MethodGet, srv.URL+"/v0/portal?format=json", nil)
	reqFrameJSON.Header.Set("Sec-Fetch-Dest", "iframe")
	respFrameJSON, err := http.DefaultClient.Do(reqFrameJSON)
	if err != nil {
		t.Fatalf("framed json request failed: %v", err)
	}
	defer respFrameJSON.Body.Close()

	var frameData map[string]any
	if err := json.NewDecoder(respFrameJSON.Body).Decode(&frameData); err != nil {
		t.Fatalf("failed to decode framed json: %v", err)
	}
	if frameData["flag"] != FlagClickjacking {
		t.Fatalf("expected framed JSON to contain flag %s, got %v", FlagClickjacking, frameData["flag"])
	}

	// 5. Transfer endpoint: gated on the framing context too.
	respTxUnframed, err := http.Post(srv.URL+"/v0/portal/transfer", "application/x-www-form-urlencoded", nil)
	if err != nil {
		t.Fatalf("failed to call transfer: %v", err)
	}
	defer respTxUnframed.Body.Close()
	if respTxUnframed.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for unframed transfer, got %d", respTxUnframed.StatusCode)
	}
	var txUnframed map[string]any
	json.NewDecoder(respTxUnframed.Body).Decode(&txUnframed)
	if txUnframed["flag"] != nil {
		t.Fatalf("unframed transfer must not return the flag, got %v", txUnframed["flag"])
	}

	reqTx, _ := http.NewRequest(http.MethodPost, srv.URL+"/v0/portal/transfer", nil)
	reqTx.Header.Set("Sec-Fetch-Dest", "iframe")
	respTx, err := http.DefaultClient.Do(reqTx)
	if err != nil {
		t.Fatalf("framed transfer failed: %v", err)
	}
	defer respTx.Body.Close()
	var txData map[string]any
	json.NewDecoder(respTx.Body).Decode(&txData)
	if txData["flag"] != FlagClickjacking {
		t.Fatalf("expected framed transfer to return flag, got %v", txData["flag"])
	}

	t.Logf("✓ Clickjacking flag gated on a real framing context; leaked %s only when framed", FlagClickjacking)
}

func TestFixedPortalFramingProtection(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	// 1. Direct navigation must include defense headers
	resp, err := http.Get(srv.URL + "/v1/portal")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on direct GET, got %d", resp.StatusCode)
	}

	if xfo := resp.Header.Get("X-Frame-Options"); xfo != "DENY" {
		t.Fatalf("expected X-Frame-Options: DENY, got %q", xfo)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("expected CSP to contain frame-ancestors 'none', got %q", csp)
	}

	bodyBytes, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(bodyBytes), FlagClickjacking) {
		t.Fatalf("v1 portal must NOT leak the secret flag")
	}

	// 2. Simulated iframe request must be rejected with 403 Forbidden
	reqFrame, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/portal", nil)
	reqFrame.Header.Set("Sec-Fetch-Dest", "iframe")
	respFrame, err := http.DefaultClient.Do(reqFrame)
	if err != nil {
		t.Fatalf("framed request failed: %v", err)
	}
	defer respFrame.Body.Close()

	if respFrame.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for iframe request, got %d", respFrame.StatusCode)
	}

	t.Logf("✓ Fix verified: v1 strictly enforces X-Frame-Options: DENY & frame-ancestors 'none'")
}

// ── Chapter 34 Flaw 2: Leaky CSP & Missing HSTS / Nosniff ────

func TestVulnerableAppCSPFlagRequiresExecution(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	injectPayload := "<script>alert(document.cookie)</script>"

	// 1. Headers: vulnerable policy, missing HSTS/nosniff — but no flag anywhere.
	resp, err := http.Get(srv.URL + "/v0/app")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "'unsafe-inline'") {
		t.Fatalf("expected vulnerable CSP to contain 'unsafe-inline', got %q", csp)
	}
	if hsts := resp.Header.Get("Strict-Transport-Security"); hsts != "" {
		t.Fatalf("expected v0 to omit Strict-Transport-Security, got %q", hsts)
	}
	if nosniff := resp.Header.Get("X-Content-Type-Options"); nosniff != "" {
		t.Fatalf("expected v0 to omit X-Content-Type-Options, got %q", nosniff)
	}

	// The reflection exists, but the flag is no longer part of the page source.
	respInject, err := http.Get(srv.URL + "/v0/app?inject=" + url.QueryEscape(injectPayload))
	if err != nil {
		t.Fatalf("inject request failed: %v", err)
	}
	defer respInject.Body.Close()
	injectBodyBytes, _ := io.ReadAll(respInject.Body)
	injectBody := string(injectBodyBytes)
	if !strings.Contains(injectBody, injectPayload) {
		t.Fatalf("expected unescaped script tag to be reflected in body")
	}
	if strings.Contains(injectBody, FlagCSP) {
		t.Fatalf("page source must not contain the flag any more")
	}

	// JSON diagnostics must not hand out the flag either.
	respJSON, err := http.Get(srv.URL + "/v0/app?format=json")
	if err != nil {
		t.Fatalf("json app request failed: %v", err)
	}
	defer respJSON.Body.Close()
	var data map[string]any
	json.NewDecoder(respJSON.Body).Decode(&data)
	if data["flag"] != nil {
		t.Fatalf("v0 JSON diagnostics must not contain the flag, got %v", data["flag"])
	}
	if data["hsts"] != false || data["nosniff"] != false {
		t.Fatalf("expected hsts=false and nosniff=false in v0")
	}

	// 2. Simulated browser without injection: nothing attacker-controlled runs.
	respBrowseNoInject, err := http.Get(srv.URL + "/v0/app/browse")
	if err != nil {
		t.Fatalf("browse request failed: %v", err)
	}
	defer respBrowseNoInject.Body.Close()
	var browseQuiet map[string]any
	json.NewDecoder(respBrowseNoInject.Body).Decode(&browseQuiet)
	if browseQuiet["attacker_script_executed"] != false || browseQuiet["flag"] != nil {
		t.Fatalf("browse without injection must not execute an attacker script or leak the flag: %v", browseQuiet)
	}

	// 3. Simulated browser with injection: the reflected script executes under
	// 'unsafe-inline' and the flag is revealed.
	respBrowse, err := http.Get(srv.URL + "/v0/app/browse?inject=" + url.QueryEscape(injectPayload))
	if err != nil {
		t.Fatalf("browse request failed: %v", err)
	}
	defer respBrowse.Body.Close()

	var browse map[string]any
	if err := json.NewDecoder(respBrowse.Body).Decode(&browse); err != nil {
		t.Fatalf("failed to decode browse json: %v", err)
	}
	if browse["attacker_script_executed"] != true {
		t.Fatalf("expected the simulated browser to execute the injected script: %v", browse)
	}
	if browse["flag"] != FlagCSP {
		t.Fatalf("expected flag %s once the injected script executed, got %v", FlagCSP, browse["flag"])
	}
	executed := browse["scripts"].([]any)
	fromInject := 0
	for _, sc := range executed {
		if sc.(map[string]any)["from_inject"] == true {
			fromInject++
		}
	}
	if fromInject == 0 {
		t.Fatalf("expected at least one executed script to come from the injection")
	}

	t.Logf("✓ CSP flag gated on actual execution: injected script ran under 'unsafe-inline' and exposed %s", FlagCSP)
}

func TestFixedAppStrictCSPHSTSAndNosniff(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/v1/app")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	// 1. Strict CSP: nonce present, no 'unsafe-inline', and no blanket 'https:'
	// script source either.
	csp := resp.Header.Get("Content-Security-Policy")
	if strings.Contains(csp, "'unsafe-inline'") {
		t.Fatalf("v1 CSP must NOT contain 'unsafe-inline', got %q", csp)
	}
	if !strings.Contains(csp, "'nonce-") {
		t.Fatalf("v1 CSP must include cryptographic nonce, got %q", csp)
	}
	if strings.Contains(csp, "https:") {
		t.Fatalf("v1 script-src must not allow arbitrary https: scripts, got %q", csp)
	}

	// 2. HSTS and nosniff.
	if hsts := resp.Header.Get("Strict-Transport-Security"); hsts != v1AppHSTS {
		t.Fatalf("expected HSTS %q, got %q", v1AppHSTS, hsts)
	}
	if nosniff := resp.Header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options: nosniff, got %q", nosniff)
	}

	// 3. Injected payload is escaped and never executes.
	injectPayload := "<script>alert('pwned')</script>"
	respInject, err := http.Get(srv.URL + "/v1/app?inject=" + url.QueryEscape(injectPayload))
	if err != nil {
		t.Fatalf("injected request failed: %v", err)
	}
	defer respInject.Body.Close()

	bodyBytes, _ := io.ReadAll(respInject.Body)
	bodyStr := string(bodyBytes)
	if strings.Contains(bodyStr, injectPayload) {
		t.Fatalf("raw script tag must not be reflected in v1")
	}
	if !strings.Contains(bodyStr, "&lt;script&gt;") {
		t.Fatalf("expected injected script to be HTML-escaped")
	}
	if strings.Contains(bodyStr, FlagCSP) {
		t.Fatalf("v1 must not leak flag %s", FlagCSP)
	}

	// 4. The simulated browser confirms the injected script is blocked and no
	// attacker script executes (no flag).
	respBrowse, err := http.Get(srv.URL + "/v1/app/browse?inject=" + url.QueryEscape(injectPayload))
	if err != nil {
		t.Fatalf("browse request failed: %v", err)
	}
	defer respBrowse.Body.Close()

	var browse map[string]any
	if err := json.NewDecoder(respBrowse.Body).Decode(&browse); err != nil {
		t.Fatalf("failed to decode browse json: %v", err)
	}
	if browse["attacker_script_executed"] != false {
		t.Fatalf("injected script must not execute under the strict policy: %v", browse)
	}
	if browse["flag"] != nil {
		t.Fatalf("blocked injection must not reveal the flag, got %v", browse["flag"])
	}
	// The escaping layer already removed the script element, so nothing from
	// the injection reaches the CSP — and the app's own nonce-bound script
	// still executes exactly once.
	if browse["executed_count"] != float64(1) {
		t.Fatalf("expected exactly the single nonce-bound app script to execute, got %v", browse["executed_count"])
	}
	if browse["blocked_count"] != float64(0) {
		t.Fatalf("escaped injection should not even reach the CSP, got blocked_count %v", browse["blocked_count"])
	}

	// 5. Exercise the CSP layer alone via the probe hook: even when a nonce-less
	// script element does reach the DOM (escaping bypassed), the policy blocks
	// it and no flag is revealed.
	probe := "<script>steal(document.cookie)</script>"
	respProbe, err := http.Get(srv.URL + "/v1/app/browse?probe=" + url.QueryEscape(probe))
	if err != nil {
		t.Fatalf("probe browse failed: %v", err)
	}
	defer respProbe.Body.Close()

	var probeReport map[string]any
	if err := json.NewDecoder(respProbe.Body).Decode(&probeReport); err != nil {
		t.Fatalf("failed to decode probe json: %v", err)
	}
	if probeReport["attacker_script_executed"] != false || probeReport["flag"] != nil {
		t.Fatalf("probe script must be blocked by the strict policy: %v", probeReport)
	}
	if probeReport["blocked_count"] != float64(1) {
		t.Fatalf("expected the probe script to be reported blocked, got %v", probeReport["blocked_count"])
	}
	if probeReport["executed_count"] != float64(1) {
		t.Fatalf("expected only the nonce-bound app script to execute, got %v", probeReport["executed_count"])
	}

	t.Logf("✓ Fix verified: v1 enforces nonce-based CSP (no unsafe-inline, no https:), HSTS, and nosniff; injected script blocked by the simulated browser")
}

// ── Nonce lifecycle: single-use and pruned ───────────────────

func TestNonceSingleUseAndPruning(t *testing.T) {
	s := NewStore()

	nonce := s.GenerateNonce()
	if !s.IsValidNonce(nonce) {
		t.Fatalf("freshly generated nonce must be valid")
	}
	if !s.ConsumeNonce(nonce) {
		t.Fatalf("first consume must succeed")
	}
	if s.IsValidNonce(nonce) {
		t.Fatalf("consumed nonce must no longer be valid")
	}
	if s.ConsumeNonce(nonce) {
		t.Fatalf("a nonce must not be consumable twice (single-use)")
	}

	// Expired nonces are pruned.
	stale := s.GenerateNonce()
	s.mu.Lock()
	s.pruneLocked(time.Now().Add(2 * time.Hour))
	s.mu.Unlock()
	if s.IsValidNonce(stale) {
		t.Fatalf("nonce older than the TTL must be pruned")
	}
	if got := s.ActiveNonceCount(); got != 0 {
		t.Fatalf("expected no active nonces after pruning, got %d", got)
	}

	t.Log("✓ Nonces are single-use and pruned once expired")
}

func TestNonceReplayBlockedInSimulatedBrowser(t *testing.T) {
	s := NewStore()
	// A valid nonce exists (as it would after the server rendered a page).
	stolen := s.GenerateNonce()

	// Two scripts both claim the nonce: the first consumes it, the second is
	// a replay and must be blocked.
	body := `<script nonce="` + stolen + `">one()</script><script nonce="` + stolen + `">two()</script>`
	policy := ParseScriptPolicy("script-src 'self' 'nonce-" + stolen + "'")
	report := EvaluateScripts(policy, body, "", s.ConsumeNonce)

	if report.ExecutedCount != 1 {
		t.Fatalf("expected exactly one script to execute, got %d (%+v)", report.ExecutedCount, report.Scripts)
	}
	if report.Scripts[1].Executed {
		t.Fatalf("replayed nonce must not execute a second script")
	}
	if !strings.Contains(report.Scripts[1].Reason, "already been consumed") {
		t.Fatalf("expected replay-block reason, got %q", report.Scripts[1].Reason)
	}

	t.Log("✓ Simulated browser blocks nonce replay (single-use enforcement)")
}

// ── Generic Range Endpoints ──────────────────────────────────

func TestVerifyEndpoint(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	// Verify Clickjacking flag
	u1 := srv.URL + "/verify?lab=clickjacking&flag=" + url.QueryEscape(FlagClickjacking)
	resp1, err := http.Get(u1)
	if err != nil || resp1.StatusCode != http.StatusOK {
		t.Fatalf("failed to verify clickjacking flag: %v, status: %d", err, resp1.StatusCode)
	}

	// Verify CSP flag
	u2 := srv.URL + "/verify?lab=csp&flag=" + url.QueryEscape(FlagCSP)
	resp2, err := http.Get(u2)
	if err != nil || resp2.StatusCode != http.StatusOK {
		t.Fatalf("failed to verify csp flag: %v, status: %d", err, resp2.StatusCode)
	}

	// Verify invalid flag is rejected
	u3 := srv.URL + "/verify?flag=FLAG{invalid_random_string}"
	resp3, err := http.Get(u3)
	if err != nil || resp3.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for invalid flag, got %d", resp3.StatusCode)
	}

	t.Logf("✓ /verify confirmed valid flags and rejected invalid flag")
}

func TestLabsAndResetEndpoints(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	// Test GET /labs
	respLabs, err := http.Get(srv.URL + "/labs")
	if err != nil || respLabs.StatusCode != http.StatusOK {
		t.Fatalf("failed to get /labs: %v", err)
	}
	defer respLabs.Body.Close()

	var labs []LabInfo
	if err := json.NewDecoder(respLabs.Body).Decode(&labs); err != nil {
		t.Fatalf("failed to decode labs catalog: %v", err)
	}
	if len(labs) != 2 {
		t.Fatalf("expected 2 labs in catalog, got %d", len(labs))
	}

	// Test POST /reset
	respReset, err := http.Post(srv.URL+"/reset", "application/json", nil)
	if err != nil || respReset.StatusCode != http.StatusOK {
		t.Fatalf("failed to post /reset: %v", err)
	}
	defer respReset.Body.Close()

	t.Logf("✓ /labs catalog and /reset verified")
}
