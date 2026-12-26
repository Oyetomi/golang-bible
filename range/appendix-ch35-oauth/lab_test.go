package oauthrange

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func setupTestServer() (*httptest.Server, *Store) {
	s := NewStore()
	mux := http.NewServeMux()
	RegisterRoutes(mux, s)
	srv := httptest.NewServer(mux)
	return srv, s
}

const (
	testClientID    = "meridian-mobile-app"
	testRedirectURI = "https://app.meridian.bank/oauth/callback"
	tamperedURI     = "https://app.meridian.bank.evil-attacker.com/oauth/callback"
	// RFC 7636 Appendix B test vector.
	testVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	testChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
)

var noRedirectClient = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
}

func authorizeParams(redirectURI, state, challenge, method string) url.Values {
	q := url.Values{}
	q.Set("client_id", testClientID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", redirectURI)
	if state != "" {
		q.Set("state", state)
	}
	if challenge != "" {
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", method)
	}
	return q
}

func getAuthorize(t *testing.T, c *http.Client, srv *httptest.Server, version string, q url.Values) *http.Response {
	t.Helper()
	resp, err := c.Get(srv.URL + "/" + version + "/authorize?" + q.Encode())
	if err != nil {
		t.Fatalf("%s/authorize failed: %v", version, err)
	}
	return resp
}

func codeAndStateFromLocation(t *testing.T, location string) (string, string) {
	t.Helper()
	u, err := url.Parse(location)
	if err != nil {
		t.Fatalf("bad Location %q: %v", location, err)
	}
	code := u.Query().Get("code")
	if code == "" {
		t.Fatalf("no authorization code in Location %q", location)
	}
	return code, u.Query().Get("state")
}

func postForm(t *testing.T, c *http.Client, target string, form url.Values) (int, map[string]any) {
	t.Helper()
	resp, err := c.PostForm(target, form)
	if err != nil {
		t.Fatalf("POST %s failed: %v", target, err)
	}
	defer resp.Body.Close()
	var data map[string]any
	json.NewDecoder(resp.Body).Decode(&data)
	return resp.StatusCode, data
}

func redeemForm(code, redirectURI, verifier string) url.Values {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", testClientID)
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	if verifier != "" {
		form.Set("code_verifier", verifier)
	}
	return form
}

// ── Challenge 1: Redirect URI Tampering ──────────────────────

func TestVulnerableRedirectTamperingReal302(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	// 1. The endpoint is a REAL authorization endpoint: it replies 302 with the
	// code + state in the Location, pointing at the attacker host.
	resp := getAuthorize(t, noRedirectClient, srv, "v0", authorizeParams(tamperedURI, "xyz987", "", ""))
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 Found from /v0/authorize, got %d", resp.StatusCode)
	}
	location := resp.Header.Get("Location")
	if !strings.HasPrefix(location, tamperedURI) {
		t.Fatalf("expected Location on attacker host %q, got %q", tamperedURI, location)
	}
	code, state := codeAndStateFromLocation(t, location)
	if state != "xyz987" {
		t.Fatalf("expected state echoed, got %q", state)
	}

	// 2. Diagnostics mirror: the flag appears for the tampered host...
	jq := authorizeParams(tamperedURI, "xyz987", "", "")
	jq.Set("format", "json")
	respJSON := getAuthorize(t, noRedirectClient, srv, "v0", jq)
	defer respJSON.Body.Close()
	var diag map[string]any
	if err := json.NewDecoder(respJSON.Body).Decode(&diag); err != nil {
		t.Fatalf("failed to decode diagnostics: %v", err)
	}
	if diag["flag"] != FlagRedirectTampering || diag["is_exfiltrated"] != true {
		t.Fatalf("expected flag + is_exfiltrated on tampered redirect, got %v", diag)
	}

	// ...and must NOT appear for the legitimate redirect.
	lq := authorizeParams(testRedirectURI, "xyz987", "", "")
	lq.Set("format", "json")
	respLegit := getAuthorize(t, noRedirectClient, srv, "v0", lq)
	defer respLegit.Body.Close()
	var legit map[string]any
	json.NewDecoder(respLegit.Body).Decode(&legit)
	if legit["flag"] != nil {
		t.Fatalf("legitimate redirect must not produce the flag, got %v", legit["flag"])
	}

	// 3. Complete the theft: redeem the stolen code at /v0/token. No PKCE,
	// no client secret — the tokens are for the victim.
	status, tok := postForm(t, http.DefaultClient, srv.URL+"/v0/token", redeemForm(code, tamperedURI, ""))
	if status != http.StatusOK {
		t.Fatalf("expected stolen code redemption to succeed, got %d (%v)", status, tok)
	}
	if tok["access_token"] == nil || tok["user"] != "alice@meridian.bank" {
		t.Fatalf("expected victim tokens, got %v", tok)
	}

	t.Logf("✓ Redirect tampering confirmed end-to-end: 302 shipped code=%s to attacker host; stolen code redeemed for victim tokens; flag %s", code, FlagRedirectTampering)
}

func TestVulnerablePKCENotEnforcedAndCodeReusable(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	resp := getAuthorize(t, noRedirectClient, srv, "v0", authorizeParams(testRedirectURI, "st1", testChallenge, "S256"))
	defer resp.Body.Close()
	code, _ := codeAndStateFromLocation(t, resp.Header.Get("Location"))

	// First redemption: no code_verifier at all, still succeeds (PKCE ignored).
	status1, tok1 := postForm(t, http.DefaultClient, srv.URL+"/v0/token", redeemForm(code, testRedirectURI, ""))
	if status1 != http.StatusOK {
		t.Fatalf("expected first redemption to succeed, got %d (%v)", status1, tok1)
	}
	if tok1["pkce_enforced"] != false || tok1["code_single_use"] != false {
		t.Fatalf("expected pkce_enforced=false and code_single_use=false, got %v", tok1)
	}

	// Second redemption of the SAME code: still succeeds; the server reports
	// the reuse but never blocks it.
	status2, tok2 := postForm(t, http.DefaultClient, srv.URL+"/v0/token", redeemForm(code, testRedirectURI, ""))
	if status2 != http.StatusOK {
		t.Fatalf("expected code reuse to succeed in v0, got %d (%v)", status2, tok2)
	}
	if tok2["code_reused"] != true {
		t.Fatalf("expected code_reused=true on the second redemption, got %v", tok2)
	}
	if tok1["access_token"] == tok2["access_token"] {
		t.Fatalf("expected a fresh token pair from the reused code")
	}

	t.Log("✓ v0 confirmed honestly exploitable: PKCE never checked, code redeemable repeatedly")
}

func TestVulnerableRefreshNoRotationNoReuseDetection(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	resp := getAuthorize(t, noRedirectClient, srv, "v0", authorizeParams(testRedirectURI, "st2", "", ""))
	defer resp.Body.Close()
	code, _ := codeAndStateFromLocation(t, resp.Header.Get("Location"))

	_, tok := postForm(t, http.DefaultClient, srv.URL+"/v0/token", redeemForm(code, testRedirectURI, ""))
	refresh, _ := tok["refresh_token"].(string)
	if refresh == "" {
		t.Fatalf("expected a refresh token, got %v", tok)
	}

	form := url.Values{"grant_type": {"refresh_token"}, "client_id": {testClientID}, "refresh_token": {refresh}}

	// First refresh and a REPLAY of the same refresh token both succeed, and
	// the refresh token is handed back unchanged (no rotation).
	status1, ref1 := postForm(t, http.DefaultClient, srv.URL+"/v0/token", form)
	status2, ref2 := postForm(t, http.DefaultClient, srv.URL+"/v0/token", form)
	if status1 != http.StatusOK || status2 != http.StatusOK {
		t.Fatalf("expected both refreshes to succeed, got %d and %d", status1, status2)
	}
	if ref1["refresh_rotated"] != false || ref2["reuse_detected"] != false {
		t.Fatalf("expected no rotation and no reuse detection, got %v / %v", ref1, ref2)
	}
	if ref1["refresh_token"] != refresh || ref2["refresh_token"] != refresh {
		t.Fatalf("expected the same refresh token back (no rotation)")
	}

	t.Log("✓ v0 confirmed: refresh tokens never rotate and replay is never detected")
}

// ── Challenge 1 defense: exact matching + PKCE ───────────────

func TestFixedRedirectExactMatchPKCEMandatoryAndReal302(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	// 1. Tampered URI: rejected.
	resp := getAuthorize(t, noRedirectClient, srv, "v1", authorizeParams(tamperedURI, "", "", ""))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for tampered redirect_uri, got %d", resp.StatusCode)
	}

	// 2. Exact URI but no PKCE challenge: rejected (OAuth 2.1 requires PKCE).
	respNoPKCE := getAuthorize(t, noRedirectClient, srv, "v1", authorizeParams(testRedirectURI, "", "", ""))
	defer respNoPKCE.Body.Close()
	if respNoPKCE.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when code_challenge is missing, got %d", respNoPKCE.StatusCode)
	}

	// 3. 'plain' method: rejected.
	respPlain := getAuthorize(t, noRedirectClient, srv, "v1", authorizeParams(testRedirectURI, "", testVerifier, "plain"))
	defer respPlain.Body.Close()
	if respPlain.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for code_challenge_method=plain, got %d", respPlain.StatusCode)
	}

	// 4. Exact URI + S256: a real 302 with a server-issued state and the
	// oauth_state session cookie.
	respOK := getAuthorize(t, noRedirectClient, srv, "v1", authorizeParams(testRedirectURI, "", testChallenge, "S256"))
	defer respOK.Body.Close()
	if respOK.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 from /v1/authorize, got %d", respOK.StatusCode)
	}
	location := respOK.Header.Get("Location")
	if !strings.HasPrefix(location, testRedirectURI) {
		t.Fatalf("expected Location on the registered URI, got %q", location)
	}
	_, state := codeAndStateFromLocation(t, location)
	if state == "" {
		t.Fatalf("expected a server-generated state in the redirect")
	}
	setCookie := respOK.Header.Get("Set-Cookie")
	if !strings.Contains(setCookie, "oauth_state="+state) || !strings.Contains(setCookie, "HttpOnly") {
		t.Fatalf("expected HttpOnly oauth_state cookie bound to the state, got %q", setCookie)
	}

	t.Log("✓ Fix verified: exact redirect matching, PKCE S256 mandatory, real 302 with per-session state cookie")
}

func TestFixedCodeSingleUsePKCEAndFamilyRevocation(t *testing.T) {
	srv, store := setupTestServer()
	defer srv.Close()

	resp := getAuthorize(t, noRedirectClient, srv, "v1", authorizeParams(testRedirectURI, "", testChallenge, "S256"))
	defer resp.Body.Close()
	code, _ := codeAndStateFromLocation(t, resp.Header.Get("Location"))

	// 1. Wrong verifier: rejected.
	statusWrong, wrong := postForm(t, http.DefaultClient, srv.URL+"/v1/token", redeemForm(code, testRedirectURI, "wrong_verifier"))
	if statusWrong != http.StatusBadRequest {
		t.Fatalf("expected 400 for wrong code_verifier, got %d (%v)", statusWrong, wrong)
	}

	// 2. Missing verifier: rejected (PKCE downgrade).
	statusMissing, _ := postForm(t, http.DefaultClient, srv.URL+"/v1/token", redeemForm(code, testRedirectURI, ""))
	if statusMissing != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing code_verifier, got %d", statusMissing)
	}

	// 3. Correct verifier: tokens.
	status, tok := postForm(t, http.DefaultClient, srv.URL+"/v1/token", redeemForm(code, testRedirectURI, testVerifier))
	if status != http.StatusOK {
		t.Fatalf("expected 200 for correct PKCE exchange, got %d (%v)", status, tok)
	}
	if tok["pkce_enforced"] != true || tok["code_single_use"] != true {
		t.Fatalf("expected pkce_enforced=true and code_single_use=true, got %v", tok)
	}
	access, _ := tok["access_token"].(string)
	refresh, _ := tok["refresh_token"].(string)

	// 4. Replay the code: rejected, and every token minted from it is revoked.
	statusReplay, replay := postForm(t, http.DefaultClient, srv.URL+"/v1/token", redeemForm(code, testRedirectURI, testVerifier))
	if statusReplay != http.StatusBadRequest {
		t.Fatalf("expected 400 on code replay, got %d (%v)", statusReplay, replay)
	}
	if desc, _ := replay["error_description"].(string); !strings.Contains(desc, "reuse detected") {
		t.Fatalf("expected reuse-detection message, got %v", replay)
	}
	stored, ok := store.LookupToken(access)
	if !ok || !stored.Revoked {
		t.Fatalf("expected the token minted from the reused code to be revoked, got %+v", stored)
	}

	// 5. The family's refresh token died with the revocation.
	form := url.Values{"grant_type": {"refresh_token"}, "client_id": {testClientID}, "refresh_token": {refresh}}
	statusRef, ref := postForm(t, http.DefaultClient, srv.URL+"/v1/token", form)
	if statusRef != http.StatusBadRequest {
		t.Fatalf("expected family refresh token to be dead, got %d (%v)", statusRef, ref)
	}

	t.Log("✓ Fix verified: PKCE S256 enforced, code single-use, reuse revoked the whole family")
}

func TestFixedRefreshRotationAndReuseDetection(t *testing.T) {
	srv, store := setupTestServer()
	defer srv.Close()

	resp := getAuthorize(t, noRedirectClient, srv, "v1", authorizeParams(testRedirectURI, "", testChallenge, "S256"))
	defer resp.Body.Close()
	code, _ := codeAndStateFromLocation(t, resp.Header.Get("Location"))

	_, tok := postForm(t, http.DefaultClient, srv.URL+"/v1/token", redeemForm(code, testRedirectURI, testVerifier))
	refresh1, _ := tok["refresh_token"].(string)
	if refresh1 == "" {
		t.Fatalf("expected a refresh token, got %v", tok)
	}

	// 1. First refresh: rotates to a NEW refresh token.
	status1, tok1 := postForm(t, http.DefaultClient, srv.URL+"/v1/token", url.Values{
		"grant_type": {"refresh_token"}, "client_id": {testClientID}, "refresh_token": {refresh1},
	})
	if status1 != http.StatusOK || tok1["refresh_rotated"] != true {
		t.Fatalf("expected rotation on first refresh, got %d (%v)", status1, tok1)
	}
	refresh2, _ := tok1["refresh_token"].(string)
	access2, _ := tok1["access_token"].(string)
	if refresh2 == "" || refresh2 == refresh1 {
		t.Fatalf("expected a different refresh token after rotation")
	}

	// 2. Replay refresh1: reuse detected; the new access token is revoked.
	status2, replay := postForm(t, http.DefaultClient, srv.URL+"/v1/token", url.Values{
		"grant_type": {"refresh_token"}, "client_id": {testClientID}, "refresh_token": {refresh1},
	})
	if status2 != http.StatusBadRequest {
		t.Fatalf("expected 400 on refresh reuse, got %d (%v)", status2, replay)
	}
	if desc, _ := replay["error_description"].(string); !strings.Contains(desc, "reuse detected") {
		t.Fatalf("expected reuse-detection message, got %v", replay)
	}
	stored, ok := store.LookupToken(access2)
	if !ok || !stored.Revoked {
		t.Fatalf("expected rotated-in access token to be revoked after reuse, got %+v", stored)
	}

	// 3. The rotated-in refresh token is dead with the family.
	status3, ref := postForm(t, http.DefaultClient, srv.URL+"/v1/token", url.Values{
		"grant_type": {"refresh_token"}, "client_id": {testClientID}, "refresh_token": {refresh2},
	})
	if status3 != http.StatusBadRequest {
		t.Fatalf("expected rotated-in refresh token to be revoked, got %d (%v)", status3, ref)
	}

	t.Log("✓ Fix verified: refresh rotation on every use; replay revoked the whole token family")
}

// ── Challenge 2: CSRF Account Linking / State validation ─────

func TestVulnerableCSRFAccountLinking(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	// 1. No state at all: linked + flag.
	resp1, err := http.Post(srv.URL+"/v0/callback", "application/json",
		strings.NewReader(`{"code":"authcode_sample_123","state":"","attacker_oauth_sub":"evil_user_99"}`))
	if err != nil {
		t.Fatalf("callback failed: %v", err)
	}
	defer resp1.Body.Close()
	var data map[string]any
	json.NewDecoder(resp1.Body).Decode(&data)
	if data["flag"] != FlagMissingState || data["linked"] != true {
		t.Fatalf("expected linked=true + flag for empty state, got %v", data)
	}

	// 2. A static, attacker-chosen state is also accepted without any
	// verification (the server never issued it): same vulnerability.
	resp2, err := http.Post(srv.URL+"/v0/callback", "application/json",
		strings.NewReader(`{"code":"authcode_sample_123","state":"static_state_123","attacker_oauth_sub":"evil_user_99"}`))
	if err != nil {
		t.Fatalf("callback failed: %v", err)
	}
	defer resp2.Body.Close()
	var data2 map[string]any
	json.NewDecoder(resp2.Body).Decode(&data2)
	if data2["flag"] != FlagMissingState || data2["linked"] != true || data2["state_verified"] != false {
		t.Fatalf("expected unverified static state to link with flag, got %v", data2)
	}

	t.Logf("✓ CSRF linking confirmed: empty and attacker-static state both link; flag %s", FlagMissingState)
}

func TestFixedCSRFStateCookieValidation(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("failed to create cookie jar: %v", err)
	}
	client := &http.Client{
		Jar:           jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
	}

	// The victim starts the real flow; the server issues state + cookie.
	resp := getAuthorize(t, client, srv, "v1", authorizeParams(testRedirectURI, "", testChallenge, "S256"))
	defer resp.Body.Close()
	code, state := codeAndStateFromLocation(t, resp.Header.Get("Location"))

	callbackBody := func(st, code, verifier string) string {
		b, _ := json.Marshal(map[string]string{
			"state": st, "code": code, "code_verifier": verifier, "client_id": testClientID,
		})
		return string(b)
	}

	// 1. Missing state (no cookie, no value): 403.
	respMissing, err := http.Post(srv.URL+"/v1/callback", "application/json", strings.NewReader(callbackBody("", code, testVerifier)))
	if err != nil {
		t.Fatalf("callback failed: %v", err)
	}
	defer respMissing.Body.Close()
	if respMissing.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for missing state, got %d", respMissing.StatusCode)
	}

	// 2. Attacker has the right-looking state but no session cookie: 403.
	respNoCookie, err := http.Post(srv.URL+"/v1/callback", "application/json", strings.NewReader(callbackBody(state, code, testVerifier)))
	if err != nil {
		t.Fatalf("callback failed: %v", err)
	}
	defer respNoCookie.Body.Close()
	if respNoCookie.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 without the session cookie, got %d", respNoCookie.StatusCode)
	}

	// 3. Wrong state with the cookie present: 403 (cookie not consumed).
	respWrong, err := client.Post(srv.URL+"/v1/callback", "application/json", strings.NewReader(callbackBody("st_wrong_value", code, testVerifier)))
	if err != nil {
		t.Fatalf("callback failed: %v", err)
	}
	defer respWrong.Body.Close()
	if respWrong.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for state mismatch, got %d", respWrong.StatusCode)
	}

	// 4. Correct state + cookie + code + verifier: the callback completes and
	// redeems the code.
	respOK, err := client.Post(srv.URL+"/v1/callback", "application/json", strings.NewReader(callbackBody(state, code, testVerifier)))
	if err != nil {
		t.Fatalf("callback failed: %v", err)
	}
	defer respOK.Body.Close()
	var data map[string]any
	json.NewDecoder(respOK.Body).Decode(&data)
	if respOK.StatusCode != http.StatusOK || data["state_verified"] != true || data["access_token"] == nil {
		t.Fatalf("expected verified callback with tokens, got %d (%v)", respOK.StatusCode, data)
	}

	// 5. The state is consumed: replaying the callback hits 403 (one state,
	// one callback).
	respReplay, err := client.Post(srv.URL+"/v1/callback", "application/json", strings.NewReader(callbackBody(state, code, testVerifier)))
	if err != nil {
		t.Fatalf("callback failed: %v", err)
	}
	defer respReplay.Body.Close()
	if respReplay.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on callback replay (state consumed), got %d", respReplay.StatusCode)
	}

	t.Log("✓ Fix verified: per-session state cookie compared in constant time, one callback per state")
}

// ── PKCE primitive + generic endpoints ───────────────────────

func TestPKCEVerification(t *testing.T) {
	// RFC 7636 Appendix B test vector.
	if got := ChallengeS256(testVerifier); got != testChallenge {
		t.Fatalf("ChallengeS256(verifier) = %q, want %q", got, testChallenge)
	}
	if !VerifyPKCE(testVerifier, testChallenge, "S256") {
		t.Fatalf("RFC 7636 S256 PKCE vector failed to verify")
	}
	if VerifyPKCE("wrong_verifier", testChallenge, "S256") {
		t.Fatalf("wrong verifier should fail PKCE verification")
	}
	if VerifyPKCE(testVerifier, testChallenge, "plain") {
		t.Fatalf("plain method should be rejected by OAuth 2.1 hardening")
	}

	t.Logf("✓ PKCE S256 verification and plain rejection verified")
}

func TestVerifyEndpoint(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	// Verify redirect flag
	u1 := srv.URL + "/verify?lab=redirect&flag=" + FlagRedirectTampering
	r1, err := http.Get(u1)
	if err != nil || r1.StatusCode != http.StatusOK {
		t.Fatalf("failed to verify redirect flag")
	}

	// Verify csrf flag
	u2 := srv.URL + "/verify?lab=csrf&flag=" + FlagMissingState
	r2, err := http.Get(u2)
	if err != nil || r2.StatusCode != http.StatusOK {
		t.Fatalf("failed to verify csrf flag")
	}

	// Invalid flag rejected
	r3, err := http.Get(srv.URL + "/verify?flag=FLAG{invalid}")
	if err != nil || r3.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid flag")
	}

	t.Logf("✓ /verify confirmed both Chapter 35 flags")
}

func TestLabsAndReset(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/labs")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("failed to get /labs: %v", err)
	}
	defer resp.Body.Close()
	var labs map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&labs); err != nil {
		t.Fatalf("failed to decode labs: %v", err)
	}
	if labs["chapter"] != float64(35) {
		t.Fatalf("expected chapter 35 in /labs, got %v", labs["chapter"])
	}

	reset, err := http.Post(srv.URL+"/reset", "application/json", nil)
	if err != nil || reset.StatusCode != http.StatusOK {
		t.Fatalf("failed to post /reset: %v", err)
	}
	defer reset.Body.Close()

	t.Logf("✓ /labs catalog and /reset verified")
}
