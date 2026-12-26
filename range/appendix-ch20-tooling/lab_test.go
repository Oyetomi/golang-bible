package toolingrange_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"toolingrange"
)

func newTestServer() (*toolingrange.Store, *httptest.Server) {
	store := toolingrange.NewStore()
	srv := httptest.NewServer(store.Routes())
	return store, srv
}

func TestV0MultiTenantIDORBypass(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	// Bob attempts to read Alice's sensitive compliance document on /v0
	req, err := http.NewRequest("GET", srv.URL+"/v0/api/documents/doc_alice_99", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+toolingrange.TokenBob)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(body), toolingrange.FlagAuthz) {
		t.Fatalf("expected response to contain flag %s, got: %s", toolingrange.FlagAuthz, string(body))
	}
	t.Logf("✓ Vulnerability confirmed: Bob accessed Alice's document and leaked flag: %s", toolingrange.FlagAuthz)
}

func TestV0AuthenticationRequired(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	// 1. Missing Authorization header
	resp, err := http.Get(srv.URL + "/v0/api/documents/doc_alice_99")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for missing token, got %d", resp.StatusCode)
	}

	// 2. Invalid Bearer token
	req, _ := http.NewRequest("GET", srv.URL+"/v0/api/documents/doc_alice_99", nil)
	req.Header.Set("Authorization", "Bearer tok_unrecognized_999")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for invalid token, got %d", resp2.StatusCode)
	}
	t.Log("✓ Verified: /v0/api/documents requires valid Bearer token authentication")
}

func TestV0ExistenceOracle(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	// Non-existent document returns 404
	reqNonExistent, _ := http.NewRequest("GET", srv.URL+"/v0/api/documents/doc_missing_404", nil)
	reqNonExistent.Header.Set("Authorization", "Bearer "+toolingrange.TokenBob)
	respNonExistent, err := http.DefaultClient.Do(reqNonExistent)
	if err != nil {
		t.Fatal(err)
	}
	respNonExistent.Body.Close()
	if respNonExistent.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing document, got %d", respNonExistent.StatusCode)
	}

	// Foreign existing document returns 200 (Oracle distinction)
	reqAliceDoc, _ := http.NewRequest("GET", srv.URL+"/v0/api/documents/doc_alice_99", nil)
	reqAliceDoc.Header.Set("Authorization", "Bearer "+toolingrange.TokenBob)
	respAliceDoc, err := http.DefaultClient.Do(reqAliceDoc)
	if err != nil {
		t.Fatal(err)
	}
	respAliceDoc.Body.Close()
	if respAliceDoc.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for foreign existing document in v0, got %d", respAliceDoc.StatusCode)
	}
	t.Log("✓ Vulnerability confirmed: v0 leaks an existence oracle (404 missing vs 200 foreign)")
}

func TestV1EnforcesOwnershipAndUniform404(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	// Bob requests his own document: 200 OK
	reqBobOwn, _ := http.NewRequest("GET", srv.URL+"/v1/api/documents/doc_bob_202", nil)
	reqBobOwn.Header.Set("Authorization", "Bearer "+toolingrange.TokenBob)
	respBobOwn, err := http.DefaultClient.Do(reqBobOwn)
	if err != nil {
		t.Fatal(err)
	}
	respBobOwn.Body.Close()
	if respBobOwn.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for Bob's own doc, got %d", respBobOwn.StatusCode)
	}

	// Bob requests Alice's document: 404 Not Found (Denied & cloaked)
	reqBobForeign, _ := http.NewRequest("GET", srv.URL+"/v1/api/documents/doc_alice_99", nil)
	reqBobForeign.Header.Set("Authorization", "Bearer "+toolingrange.TokenBob)
	respBobForeign, err := http.DefaultClient.Do(reqBobForeign)
	if err != nil {
		t.Fatal(err)
	}
	respBobForeign.Body.Close()
	if respBobForeign.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found when Bob requests Alice's doc in v1, got %d", respBobForeign.StatusCode)
	}

	// Bob requests missing document: uniform 404 Not Found
	reqBobMissing, _ := http.NewRequest("GET", srv.URL+"/v1/api/documents/doc_missing_404", nil)
	reqBobMissing.Header.Set("Authorization", "Bearer "+toolingrange.TokenBob)
	respBobMissing, err := http.DefaultClient.Do(reqBobMissing)
	if err != nil {
		t.Fatal(err)
	}
	respBobMissing.Body.Close()
	if respBobMissing.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found for missing doc, got %d", respBobMissing.StatusCode)
	}

	// Alice requests her own document: 200 OK with flag
	reqAliceOwn, _ := http.NewRequest("GET", srv.URL+"/v1/api/documents/doc_alice_99", nil)
	reqAliceOwn.Header.Set("Authorization", "Bearer "+toolingrange.TokenAlice)
	respAliceOwn, err := http.DefaultClient.Do(reqAliceOwn)
	if err != nil {
		t.Fatal(err)
	}
	defer respAliceOwn.Body.Close()
	if respAliceOwn.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for Alice's own doc in v1, got %d", respAliceOwn.StatusCode)
	}
	body, _ := io.ReadAll(respAliceOwn.Body)
	if !strings.Contains(string(body), toolingrange.FlagAuthz) {
		t.Fatalf("expected Alice's response to contain flag, got: %s", string(body))
	}

	t.Log("✓ Fix verified: v1 enforces strict ownership check and uniform 404")
}

func TestV0Soft404AndCloakedDiagnostics(t *testing.T) {
	store, srv := newTestServer()
	defer srv.Close()
	store.Reset()

	// Decoy path returns HTTP 200 OK with soft-404 body
	respDecoy, err := http.Get(srv.URL + "/v0/internal/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer respDecoy.Body.Close()
	if respDecoy.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for soft-404 decoy, got %d", respDecoy.StatusCode)
	}
	bodyDecoy, _ := io.ReadAll(respDecoy.Body)
	if !strings.Contains(string(bodyDecoy), `"error":"not found"`) {
		t.Fatalf("expected soft-404 body, got: %s", string(bodyDecoy))
	}

	// Real administrative diagnostics path returns FlagProbe
	respDiag, err := http.Get(srv.URL + "/v0/internal/diagnostics")
	if err != nil {
		t.Fatal(err)
	}
	defer respDiag.Body.Close()
	if respDiag.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for diagnostics endpoint, got %d", respDiag.StatusCode)
	}
	bodyDiag, _ := io.ReadAll(respDiag.Body)
	if !strings.Contains(string(bodyDiag), toolingrange.FlagProbe) {
		t.Fatalf("expected response to contain flag %s, got: %s", toolingrange.FlagProbe, string(bodyDiag))
	}

	t.Logf("✓ Verified: v0 soft-404 cloaking decoy and administrative flag: %s", toolingrange.FlagProbe)
}

func TestV0RateLimitingOnFastScanning(t *testing.T) {
	store, srv := newTestServer()
	defer srv.Close()
	store.Reset()

	got429 := false
	for i := 0; i < 10; i++ {
		resp, err := http.Get(srv.URL + "/v0/internal/scan_test")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}

	if !got429 {
		t.Fatal("expected 429 Too Many Requests during rapid unpaced scanning burst")
	}
	t.Log("✓ Verified: unpaced scanning against /v0/internal triggers HTTP 429 rate limit")
}

func TestV1RFC404Uniformity(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	// Decoy path on v1 returns standard RFC HTTP 404 Not Found
	respDecoy, err := http.Get(srv.URL + "/v1/internal/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer respDecoy.Body.Close()
	if respDecoy.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found for decoy on v1, got %d", respDecoy.StatusCode)
	}

	// Diagnostics on v1 returns 200 OK
	respDiag, err := http.Get(srv.URL + "/v1/internal/diagnostics")
	if err != nil {
		t.Fatal(err)
	}
	defer respDiag.Body.Close()
	if respDiag.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for diagnostics on v1, got %d", respDiag.StatusCode)
	}

	t.Log("✓ Verified: v1 adheres to standard RFC HTTP status codes")
}

func TestVerifyEndpoint(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	// 1. Verify FlagAuthz
	resp1, err := http.Get(srv.URL + "/verify?lab=authz&flag=" + toolingrange.FlagAuthz)
	if err != nil {
		t.Fatal(err)
	}
	defer resp1.Body.Close()
	var res1 map[string]any
	json.NewDecoder(resp1.Body).Decode(&res1)
	if res1["solved"] != true {
		t.Fatalf("expected verify to accept FlagAuthz, got %v", res1)
	}

	// 2. Verify FlagProbe
	resp2, err := http.Get(srv.URL + "/verify?lab=probe&flag=" + toolingrange.FlagProbe)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	var res2 map[string]any
	json.NewDecoder(resp2.Body).Decode(&res2)
	if res2["solved"] != true {
		t.Fatalf("expected verify to accept FlagProbe, got %v", res2)
	}

	// 3. Verify invalid flag
	resp3, err := http.Get(srv.URL + "/verify?lab=authz&flag=FLAG{fake_invalid_flag}")
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad flag, got %d", resp3.StatusCode)
	}

	t.Log("✓ Verified: /verify correctly validates both captured flags")
}

// TestChapter20AuthzMatrixFuzzer implements the two-user authorization matrix fuzzer
// as taught in Chapter 20 of the text.
func TestChapter20AuthzMatrixFuzzer(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	type MatrixCase struct {
		name       string
		token      string
		docID      string
		wantSecure int // Expected status in a secure multi-tenant system (v1)
	}

	// The authorization matrix: cross-principal reads must be denied (404)
	matrix := []MatrixCase{
		{name: "Alice reads own doc", token: toolingrange.TokenAlice, docID: "doc_alice_99", wantSecure: 200},
		{name: "Alice reads Bob's doc (cross-tenant deny)", token: toolingrange.TokenAlice, docID: "doc_bob_202", wantSecure: 404},
		{name: "Bob reads own doc", token: toolingrange.TokenBob, docID: "doc_bob_202", wantSecure: 200},
		{name: "Bob reads Alice's doc (cross-tenant deny)", token: toolingrange.TokenBob, docID: "doc_alice_99", wantSecure: 404},
		{name: "Anonymous reads Alice's doc", token: "", docID: "doc_alice_99", wantSecure: 401},
	}

	// 1. Audit v0 with the fuzzer: detect IDOR violation on cross-tenant test
	v0Violations := 0
	for _, c := range matrix {
		req, _ := http.NewRequest("GET", srv.URL+"/v0/api/documents/"+c.docID, nil)
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()

		if resp.StatusCode != c.wantSecure {
			v0Violations++
			t.Logf("  [v0 Fuzzer Flagged Violation] Case: %s -> Got %d, Expected %d", c.name, resp.StatusCode, c.wantSecure)
		}
	}
	if v0Violations != 2 { // Both cross-tenant cases (Alice->Bob and Bob->Alice) leak in v0
		t.Fatalf("expected exactly 2 matrix violations in v0, found %d", v0Violations)
	}
	t.Log("✓ Chapter 20 Authz Matrix Fuzzer successfully caught the v0 IDOR flaws")

	// 2. Audit v1 with the fuzzer: assert 100% compliance
	for _, c := range matrix {
		req, _ := http.NewRequest("GET", srv.URL+"/v1/api/documents/"+c.docID, nil)
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()

		if resp.StatusCode != c.wantSecure {
			t.Fatalf("[v1 Fuzzer Regression] Case: %s -> Got %d, Expected %d", c.name, resp.StatusCode, c.wantSecure)
		}
	}
	t.Log("✓ Chapter 20 Authz Matrix Fuzzer verified v1 is 100% compliant with zero cross-tenant leaks")
}
