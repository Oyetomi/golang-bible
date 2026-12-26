package corsrange_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"corsrange"
)

func newTestServer() (*corsrange.Store, *httptest.Server) {
	store := corsrange.NewStore()
	srv := httptest.NewServer(store.Routes())
	return store, srv
}

func TestVulnerableCORSReflectsArbitraryOriginAndCredentials(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	req, err := http.NewRequest("GET", srv.URL+"/v0/api/account", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "https://attacker.evil")
	req.Header.Set("Cookie", corsrange.ValidSessionCookie)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	allowOrigin := resp.Header.Get("Access-Control-Allow-Origin")
	if allowOrigin != "https://attacker.evil" {
		t.Fatalf("expected reflected allow-origin 'https://attacker.evil', got %q", allowOrigin)
	}

	allowCreds := resp.Header.Get("Access-Control-Allow-Credentials")
	if allowCreds != "true" {
		t.Fatalf("expected Access-Control-Allow-Credentials 'true', got %q", allowCreds)
	}

	bodyBytes, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(bodyBytes), corsrange.FlagCORS) {
		t.Fatalf("expected response to contain flag %s, got: %s", corsrange.FlagCORS, string(bodyBytes))
	}
	t.Logf("✓ Vulnerability confirmed: v0 reflected attacker origin with credentials and leaked flag: %s", corsrange.FlagCORS)
}

func TestVulnerableCORSReflectsNullOrigin(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	req, _ := http.NewRequest("GET", srv.URL+"/v0/api/account", nil)
	req.Header.Set("Origin", "null")
	req.Header.Set("Cookie", corsrange.ValidSessionCookie)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.Header.Get("Access-Control-Allow-Origin") != "null" {
		t.Fatalf("expected reflected 'null' origin, got %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
	t.Log("✓ Vulnerability confirmed: v0 accepted 'null' origin")
}

func TestFixedCORSRejectsUntrustedOrigin(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	req, _ := http.NewRequest("GET", srv.URL+"/v1/api/account", nil)
	req.Header.Set("Origin", "https://attacker.evil")
	req.Header.Set("Cookie", corsrange.ValidSessionCookie)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for untrusted origin, got %d", resp.StatusCode)
	}

	if resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("expected no Access-Control-Allow-Origin header for untrusted origin, got %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
	t.Log("✓ Fix verified: v1 refused cross-origin access to https://attacker.evil")
}

func TestFixedCORSRejectsSubdomainBypass(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	// Attempt regex/suffix bypass
	req, _ := http.NewRequest("GET", srv.URL+"/v1/api/account", nil)
	req.Header.Set("Origin", "https://meridian.bank.attacker.com")
	req.Header.Set("Cookie", corsrange.ValidSessionCookie)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for suffix bypass attempt, got %d", resp.StatusCode)
	}
	t.Log("✓ Fix verified: v1 exact allowlist defeated subdomain spoofing bypass")
}

func TestFixedCORSAcceptsLegitimateOrigin(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	req, _ := http.NewRequest("GET", srv.URL+"/v1/api/account", nil)
	req.Header.Set("Origin", "https://app.meridian.bank")
	req.Header.Set("Cookie", corsrange.ValidSessionCookie)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for trusted origin, got %d", resp.StatusCode)
	}

	if resp.Header.Get("Access-Control-Allow-Origin") != "https://app.meridian.bank" {
		t.Fatalf("expected allow-origin 'https://app.meridian.bank', got %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
	t.Log("✓ Fix verified: v1 correctly serves legitimate origin https://app.meridian.bank")
}

func TestVerifyEndpoint(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/verify?flag=" + corsrange.FlagCORS)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var res map[string]any
	json.NewDecoder(resp.Body).Decode(&res)
	if res["solved"] != true {
		t.Fatalf("expected /verify to confirm flag as solved, got %v", res)
	}
	t.Log("✓ /verify confirmed flag")
}
