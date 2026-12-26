package tlsprintrange

import (
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testEdgeSecret = "test-edge-secret"

func setupTestServer(t *testing.T) (*httptest.Server, *Store, *http.Client) {
	t.Helper()
	store := NewStoreWithSecret(testEdgeSecret)
	mux := http.NewServeMux()
	RegisterRoutes(mux, store)

	cert, err := GenerateSelfSignedCert()
	if err != nil {
		t.Fatalf("failed to generate in-memory TLS certificate: %v", err)
	}

	ts := httptest.NewUnstartedServer(mux)
	ts.TLS = &tls.Config{
		Certificates: []tls.Certificate{cert},
		GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
			store.RecordClientHello(chi)
			return nil, nil
		},
	}
	ts.StartTLS()

	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
			},
		},
	}

	return ts, store, client
}

func TestCatalogAndReset(t *testing.T) {
	ts, _, client := setupTestServer(t)
	defer ts.Close()

	// 1. Test GET /labs
	resp, err := client.Get(ts.URL + "/labs")
	if err != nil {
		t.Fatalf("failed to GET /labs: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK from /labs, got %d", resp.StatusCode)
	}

	var labs []LabInfo
	if err := json.NewDecoder(resp.Body).Decode(&labs); err != nil {
		t.Fatalf("failed to decode labs json: %v", err)
	}

	if len(labs) != 2 {
		t.Fatalf("expected 2 labs in catalog, got %d", len(labs))
	}

	// 2. Test POST /reset
	respReset, err := client.Post(ts.URL+"/reset", "application/json", nil)
	if err != nil {
		t.Fatalf("failed to POST /reset: %v", err)
	}
	defer respReset.Body.Close()

	if respReset.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK from /reset, got %d", respReset.StatusCode)
	}
}

func TestV0NaiveUserAgentGate(t *testing.T) {
	ts, _, client := setupTestServer(t)
	defer ts.Close()

	// 1. Request with standard Go-http-client should be blocked
	req1, err := http.NewRequest(http.MethodGet, ts.URL+"/v0/api/intel", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req1.Header.Set("User-Agent", "Go-http-client/1.1")

	resp1, err := client.Do(req1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp1.Body.Close()

	if resp1.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for Go-http-client, got %d", resp1.StatusCode)
	}

	body1, _ := io.ReadAll(resp1.Body)
	if !strings.Contains(string(body1), "403 Bot Detected (User-Agent)") {
		t.Fatalf("expected error message to contain '403 Bot Detected (User-Agent)', got: %s", string(body1))
	}

	// 2. Request with spoofed Chrome User-Agent should pass and leak FlagNaiveUA
	req2, err := http.NewRequest(http.MethodGet, ts.URL+"/v0/api/intel", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req2.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36")

	resp2, err := client.Do(req2)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for spoofed Chrome UA, got %d", resp2.StatusCode)
	}

	var data2 map[string]any
	if err := json.NewDecoder(resp2.Body).Decode(&data2); err != nil {
		t.Fatalf("failed to decode json response: %v", err)
	}

	if data2["flag"] != FlagNaiveUA {
		t.Fatalf("expected flag %s, got %v", FlagNaiveUA, data2["flag"])
	}
	t.Logf("✓ Flaw 1 verified: Naive User-Agent spoof leaked %s", FlagNaiveUA)
}

const chromeUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36"

// TestV1RejectsUntrustedFingerprintClaim proves the headline control is real:
// a client cannot vouch for its own JA3 by simply adding a header. Without the
// trusted-origin proof (X-Edge-Auth), the fingerprint assertion is rejected —
// whether it carries the allowlisted Chrome JA3 or a spoofed different one.
func TestV1RejectsUntrustedFingerprintClaim(t *testing.T) {
	ts, _, client := setupTestServer(t)
	defer ts.Close()

	// (a) Untrusted client, correct allowlisted JA3, no edge secret: rejected.
	req1, err := http.NewRequest(http.MethodGet, ts.URL+"/v1/api/intel", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req1.Header.Set("User-Agent", chromeUA)
	req1.Header.Set("X-Client-JA3", TargetChromeJA3)

	resp1, err := client.Do(req1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp1.Body.Close()

	if resp1.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for unauthenticated fingerprint assertion, got %d", resp1.StatusCode)
	}
	body1, _ := io.ReadAll(resp1.Body)
	if !strings.Contains(string(body1), "untrusted fingerprint assertion") {
		t.Fatalf("expected untrusted-assertion error, got: %s", string(body1))
	}

	// (c) Untrusted client spoofing a *different* fingerprint: also rejected.
	req2, err := http.NewRequest(http.MethodGet, ts.URL+"/v1/api/intel", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req2.Header.Set("User-Agent", chromeUA)
	req2.Header.Set("X-TLS-JA3", "771,4865-4866-4867,10-11-35-16-5-13-18-51-45-43-27,29-23-24,0")

	resp2, err := client.Do(req2)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for spoofed fingerprint without proof, got %d", resp2.StatusCode)
	}

	// A real Go TLS client claiming Chrome with no assertion at all is rejected too.
	req3, err := http.NewRequest(http.MethodGet, ts.URL+"/v1/api/intel", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req3.Header.Set("User-Agent", chromeUA)

	resp3, err := client.Do(req3)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp3.Body.Close()

	if resp3.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Go TLS client claiming Chrome, got %d", resp3.StatusCode)
	}
	t.Log("✓ Untrusted fingerprint assertions rejected for correct, spoofed, and absent fingerprints")
}

// TestV1AcceptsTrustedProxyFingerprint proves the gate still works for its real
// caller: the TLS-terminating edge that proves its identity with the shared
// secret and asserts an allowlisted fingerprint.
func TestV1AcceptsTrustedProxyFingerprint(t *testing.T) {
	ts, _, client := setupTestServer(t)
	defer ts.Close()

	send := func(secret, fingerprintHeader, fingerprint string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, ts.URL+"/v1/api/intel", nil)
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}
		req.Header.Set("User-Agent", chromeUA)
		if secret != "" {
			req.Header.Set(ProxySecretHeader, secret)
		}
		if fingerprintHeader != "" {
			req.Header.Set(fingerprintHeader, fingerprint)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(body)
	}

	// (b) Trusted proxy + allowlisted raw JA3: accepted, flag returned.
	resp1, body1 := send(testEdgeSecret, FingerprintHeader, TargetChromeJA3)
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for trusted proxy + allowlisted JA3, got %d: %s", resp1.StatusCode, body1)
	}
	var data1 map[string]any
	if err := json.Unmarshal([]byte(body1), &data1); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if data1["flag"] != FlagJA3 {
		t.Fatalf("expected flag %s, got %v", FlagJA3, data1["flag"])
	}

	// Trusted proxy + allowlisted MD5 digest via the legacy header name: accepted.
	resp2, _ := send(testEdgeSecret, "X-TLS-JA3", TargetChromeJA3Hash)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for trusted proxy + JA3 digest, got %d", resp2.StatusCode)
	}

	// Correct JA3 but the wrong secret: rejected (the proof, not the value, is the gate).
	resp3, _ := send("wrong-secret", FingerprintHeader, TargetChromeJA3)
	if resp3.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong edge secret, got %d", resp3.StatusCode)
	}

	// Correct secret but a non-allowlisted fingerprint: rejected.
	resp4, _ := send(testEdgeSecret, FingerprintHeader, "771,4865-4866-4867,10-11,29-23-24,0")
	if resp4.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-allowlisted JA3, got %d", resp4.StatusCode)
	}
	t.Logf("✓ Trusted edge accepted with allowlisted JA3 and rejected wrong secret / wrong fingerprint")
}

// TestProxySecretFromEnv documents that the deployment secret is configuration,
// not a constant compiled into the client.
func TestProxySecretFromEnv(t *testing.T) {
	t.Setenv("TLS_PROXY_SECRET", "operator-configured-secret")
	if got := ProxySecretFromEnv(); got != "operator-configured-secret" {
		t.Fatalf("expected env secret, got %q", got)
	}
	t.Setenv("TLS_PROXY_SECRET", "")
	if got := ProxySecretFromEnv(); got != DefaultProxySecret {
		t.Fatalf("expected fallback %q, got %q", DefaultProxySecret, got)
	}
}

func TestFlagVerification(t *testing.T) {
	ts, _, client := setupTestServer(t)
	defer ts.Close()

	// 1. Verify FlagNaiveUA
	resp1, err := client.Get(ts.URL + "/verify?lab=naive_ua&flag=" + FlagNaiveUA)
	if err != nil {
		t.Fatalf("failed to verify flag 1: %v", err)
	}
	defer resp1.Body.Close()

	var res1 map[string]any
	json.NewDecoder(resp1.Body).Decode(&res1)
	if res1["solved"] != true {
		t.Fatalf("expected solved=true for FlagNaiveUA, got %v", res1["solved"])
	}

	// 2. Verify FlagJA3
	resp2, err := client.Get(ts.URL + "/verify?lab=ja3&flag=" + FlagJA3)
	if err != nil {
		t.Fatalf("failed to verify flag 2: %v", err)
	}
	defer resp2.Body.Close()

	var res2 map[string]any
	json.NewDecoder(resp2.Body).Decode(&res2)
	if res2["solved"] != true {
		t.Fatalf("expected solved=true for FlagJA3, got %v", res2["solved"])
	}

	// 3. Invalid flag
	resp3, err := client.Get(ts.URL + "/verify?lab=ja3&flag=FLAG{fake_invalid_flag}")
	if err != nil {
		t.Fatalf("failed to test invalid flag: %v", err)
	}
	defer resp3.Body.Close()

	if resp3.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for invalid flag, got %d", resp3.StatusCode)
	}
}

func TestGREASEDetection(t *testing.T) {
	// All 16 RFC 8701 GREASE values
	greaseValues := []uint16{
		0x0a0a, 0x1a1a, 0x2a2a, 0x3a3a,
		0x4a4a, 0x5a5a, 0x6a6a, 0x7a7a,
		0x8a8a, 0x9a9a, 0xaaaa, 0xbaba,
		0xcaca, 0xdada, 0xeaea, 0xfafa,
	}

	for _, v := range greaseValues {
		if !IsGREASE(v) {
			t.Errorf("expected %#04x to be recognized as GREASE", v)
		}
	}

	// Non-GREASE values
	nonGrease := []uint16{0x1301, 0x1302, 0x1303, 0xc02b, 0xc02f, 0x0000, 0x0a0b, 0x1a2a}
	for _, v := range nonGrease {
		if IsGREASE(v) {
			t.Errorf("expected %#04x to NOT be recognized as GREASE", v)
		}
	}

	// Test StripGREASE
	raw := []uint16{0x1a1a, 0x1301, 0x1302, 0x5a5a, 0xc02b}
	cleaned := StripGREASE(raw)
	if len(cleaned) != 3 || cleaned[0] != 0x1301 || cleaned[1] != 0x1302 || cleaned[2] != 0xc02b {
		t.Errorf("StripGREASE failed: got %#04x", cleaned)
	}
}
