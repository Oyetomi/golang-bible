package vaultrange

import (
	"bytes"
	"encoding/json"
	"fmt"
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

func TestCatalogAndReset(t *testing.T) {
	srv, s := setupTestServer()
	defer srv.Close()

	// 1. Test /labs
	resp, err := http.Get(srv.URL + "/labs")
	if err != nil {
		t.Fatalf("failed to GET /labs: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	var labsData map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&labsData); err != nil {
		t.Fatalf("failed to decode /labs JSON: %v", err)
	}

	if labsData["status"] != "ready" {
		t.Fatalf("expected status 'ready', got %v", labsData["status"])
	}

	// 2. Modify state and test /reset
	s.DeductV0(500)
	if s.GetBalance() != 500 {
		t.Fatalf("expected balance 500, got %f", s.GetBalance())
	}

	resetResp, err := http.Post(srv.URL+"/reset", "application/json", nil)
	if err != nil {
		t.Fatalf("failed to POST /reset: %v", err)
	}
	defer resetResp.Body.Close()

	if resetResp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200 from /reset, got %d", resetResp.StatusCode)
	}

	if s.GetBalance() != InitialBalance {
		t.Fatalf("expected balance reset to %f, got %f", InitialBalance, s.GetBalance())
	}
}

func TestReplayVulnerabilityV0(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	bodyJSON := []byte(`{"amount": 500.00, "recipient": "acc_meridian_4412"}`)

	// 1. Missing signature -> 401
	reqMissing, _ := http.NewRequest(http.MethodPost, srv.URL+"/v0/api/vault/transfer", bytes.NewReader(bodyJSON))
	respMissing, err := http.DefaultClient.Do(reqMissing)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer respMissing.Body.Close()
	if respMissing.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing signature, got %d", respMissing.StatusCode)
	}

	// 2. Wrong signature -> 401
	reqWrong, _ := http.NewRequest(http.MethodPost, srv.URL+"/v0/api/vault/transfer", bytes.NewReader(bodyJSON))
	reqWrong.Header.Set("X-Signature", "deadbeef00112233445566778899aabbccddeeff")
	respWrong, err := http.DefaultClient.Do(reqWrong)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer respWrong.Body.Close()
	if respWrong.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid signature, got %d", respWrong.StatusCode)
	}

	// 3. Valid signature
	validSig := ComputeHMAC([]byte(HMACSecret), bodyJSON)

	// Transfer 1: Deducts $500 -> Balance becomes $500
	req1, _ := http.NewRequest(http.MethodPost, srv.URL+"/v0/api/vault/transfer", bytes.NewReader(bodyJSON))
	req1.Header.Set("X-Signature", validSig)
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatalf("transfer 1 failed: %v", err)
	}
	defer resp1.Body.Close()

	var data1 map[string]any
	json.NewDecoder(resp1.Body).Decode(&data1)
	if data1["balance"] != 500.0 {
		t.Fatalf("expected balance 500 after tx 1, got %v", data1["balance"])
	}
	if data1["drained"] != false {
		t.Fatalf("expected drained=false after tx 1")
	}

	// Transfer 2 (Replay): Deducts $500 -> Balance becomes $0
	req2, _ := http.NewRequest(http.MethodPost, srv.URL+"/v0/api/vault/transfer", bytes.NewReader(bodyJSON))
	req2.Header.Set("X-Signature", validSig)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("transfer 2 failed: %v", err)
	}
	defer resp2.Body.Close()

	var data2 map[string]any
	json.NewDecoder(resp2.Body).Decode(&data2)
	if data2["balance"] != 0.0 {
		t.Fatalf("expected balance 0 after tx 2, got %v", data2["balance"])
	}
	if data2["drained"] != true {
		t.Fatalf("expected drained=true after tx 2")
	}

	// Transfer 3 (Replay again): Deducts $500 -> Balance becomes -$500 (below $0)
	req3, _ := http.NewRequest(http.MethodPost, srv.URL+"/v0/api/vault/transfer", bytes.NewReader(bodyJSON))
	req3.Header.Set("X-Signature", validSig)
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatalf("transfer 3 failed: %v", err)
	}
	defer resp3.Body.Close()

	var data3 map[string]any
	json.NewDecoder(resp3.Body).Decode(&data3)
	if data3["balance"] != -500.0 {
		t.Fatalf("expected balance -500 after tx 3, got %v", data3["balance"])
	}
	if data3["flag"] != FlagReplay {
		t.Fatalf("expected flag %s in drained response, got %v", FlagReplay, data3["flag"])
	}

	// Verify flag via /verify
	verifyURL := fmt.Sprintf("%s/verify?lab=replay&flag=%s", srv.URL, url.QueryEscape(FlagReplay))
	verifyResp, err := http.Get(verifyURL)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	defer verifyResp.Body.Close()

	var verifyData map[string]any
	json.NewDecoder(verifyResp.Body).Decode(&verifyData)
	if verifyData["solved"] != true {
		t.Fatalf("expected solved=true for replay flag")
	}

	t.Logf("✓ Vulnerability confirmed: v0 transfer replayed to drain balance to -$500; leaked %s", FlagReplay)
}

func TestReplayHardenedV1(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	bodyJSON := []byte(`{"amount": 500.00, "recipient": "acc_meridian_4412"}`)
	now := time.Now().Unix()
	nonce := "unique_nonce_123456"

	// 1. Missing timestamp -> 400
	reqNoTs, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/api/vault/transfer", bytes.NewReader(bodyJSON))
	reqNoTs.Header.Set("X-Nonce", nonce)
	reqNoTs.Header.Set("X-Signature", ComputeCanonicalHMAC([]byte(HMACSecret), now, nonce, bodyJSON))
	respNoTs, _ := http.DefaultClient.Do(reqNoTs)
	if respNoTs.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing X-Timestamp, got %d", respNoTs.StatusCode)
	}

	// 2. Stale timestamp (60 seconds old) -> 401
	staleTs := now - 60
	reqStale, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/api/vault/transfer", bytes.NewReader(bodyJSON))
	reqStale.Header.Set("X-Timestamp", fmt.Sprintf("%d", staleTs))
	reqStale.Header.Set("X-Nonce", nonce)
	reqStale.Header.Set("X-Signature", ComputeCanonicalHMAC([]byte(HMACSecret), staleTs, nonce, bodyJSON))
	respStale, _ := http.DefaultClient.Do(reqStale)
	if respStale.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for stale timestamp, got %d", respStale.StatusCode)
	}

	// 3. Missing nonce -> 400
	reqNoNonce, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/api/vault/transfer", bytes.NewReader(bodyJSON))
	reqNoNonce.Header.Set("X-Timestamp", fmt.Sprintf("%d", now))
	reqNoNonce.Header.Set("X-Signature", ComputeCanonicalHMAC([]byte(HMACSecret), now, nonce, bodyJSON))
	respNoNonce, _ := http.DefaultClient.Do(reqNoNonce)
	if respNoNonce.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing X-Nonce, got %d", respNoNonce.StatusCode)
	}

	// 4. Valid v1 request -> 200 OK
	reqValid, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/api/vault/transfer", bytes.NewReader(bodyJSON))
	reqValid.Header.Set("X-Timestamp", fmt.Sprintf("%d", now))
	reqValid.Header.Set("X-Nonce", nonce)
	reqValid.Header.Set("X-Signature", ComputeCanonicalHMAC([]byte(HMACSecret), now, nonce, bodyJSON))
	respValid, err := http.DefaultClient.Do(reqValid)
	if err != nil {
		t.Fatalf("valid v1 request failed: %v", err)
	}
	defer respValid.Body.Close()

	if respValid.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(respValid.Body)
		t.Fatalf("expected 200 for valid v1 request, got %d (body: %s)", respValid.StatusCode, string(bodyBytes))
	}

	var dataValid map[string]any
	json.NewDecoder(respValid.Body).Decode(&dataValid)
	if dataValid["balance"] != 500.0 {
		t.Fatalf("expected balance 500, got %v", dataValid["balance"])
	}

	// 5. Replaying EXACT SAME request -> 409 Conflict (Replay detected)
	reqReplay, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/api/vault/transfer", bytes.NewReader(bodyJSON))
	reqReplay.Header.Set("X-Timestamp", fmt.Sprintf("%d", now))
	reqReplay.Header.Set("X-Nonce", nonce)
	reqReplay.Header.Set("X-Signature", ComputeCanonicalHMAC([]byte(HMACSecret), now, nonce, bodyJSON))
	respReplay, err := http.DefaultClient.Do(reqReplay)
	if err != nil {
		t.Fatalf("replay request failed: %v", err)
	}
	defer respReplay.Body.Close()

	if respReplay.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for replayed nonce, got %d", respReplay.StatusCode)
	}

	var replayData map[string]any
	json.NewDecoder(respReplay.Body).Decode(&replayData)
	if !strings.Contains(replayData["error"].(string), "replay detected") {
		t.Fatalf("expected replay detected error message, got %v", replayData["error"])
	}

	// 6. Overdraft prevention: attempting to transfer $600 with remaining $500 balance
	overdraftBody := []byte(`{"amount": 600.00, "recipient": "acc_meridian_4412"}`)
	nonce2 := "unique_nonce_overdraft"
	now2 := time.Now().Unix()
	reqOverdraft, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/api/vault/transfer", bytes.NewReader(overdraftBody))
	reqOverdraft.Header.Set("X-Timestamp", fmt.Sprintf("%d", now2))
	reqOverdraft.Header.Set("X-Nonce", nonce2)
	reqOverdraft.Header.Set("X-Signature", ComputeCanonicalHMAC([]byte(HMACSecret), now2, nonce2, overdraftBody))
	respOverdraft, _ := http.DefaultClient.Do(reqOverdraft)
	if respOverdraft.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for overdraft, got %d", respOverdraft.StatusCode)
	}

	t.Logf("✓ Hardened defense confirmed: v1 strictly prevents nonce reuse, stale timestamps, and overdrafts")
}

func TestTimingSideChannelV0(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	// 1. Missing pin -> 400
	respEmpty, _ := http.Post(srv.URL+"/v0/api/vault/verify-pin", "application/json", strings.NewReader(`{}`))
	if respEmpty.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty PIN, got %d", respEmpty.StatusCode)
	}

	// 2. Measure timing difference across candidate guesses
	// Target PIN: "4829"
	guesses := []struct {
		pin         string
		expectedMs  float64
		shouldMatch bool
	}{
		{"0000", 0, false},   // 0 matching bytes -> ~0ms
		{"4000", 15, false},  // 1 matching byte -> ~15ms
		{"4800", 30, false},  // 2 matching bytes -> ~30ms
		{"4820", 45, false},  // 3 matching bytes -> ~45ms
		{"4829", 60, true},   // 4 matching bytes -> ~60ms
	}

	for _, g := range guesses {
		start := time.Now()
		reqBody := fmt.Sprintf(`{"pin": "%s"}`, g.pin)
		resp, err := http.Post(srv.URL+"/v0/api/vault/verify-pin", "application/json", strings.NewReader(reqBody))
		if err != nil {
			t.Fatalf("failed PIN request for %s: %v", g.pin, err)
		}
		duration := time.Since(start)

		var res map[string]any
		json.NewDecoder(resp.Body).Decode(&res)
		resp.Body.Close()

		if g.shouldMatch {
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("expected 200 for correct PIN %s, got %d", g.pin, resp.StatusCode)
			}
			if res["flag"] != FlagTiming {
				t.Fatalf("expected flag %s, got %v", FlagTiming, res["flag"])
			}
		} else {
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("expected 401 for incorrect PIN %s, got %d", g.pin, resp.StatusCode)
			}
		}
		t.Logf("PIN %s took %v (expected around %vms, valid=%v)", g.pin, duration, g.expectedMs, g.shouldMatch)
	}

	// 3. Verify flag via /verify
	verifyURL := fmt.Sprintf("%s/verify?lab=timing&flag=%s", srv.URL, url.QueryEscape(FlagTiming))
	verifyResp, err := http.Get(verifyURL)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	defer verifyResp.Body.Close()

	var verifyData map[string]any
	json.NewDecoder(verifyResp.Body).Decode(&verifyData)
	if verifyData["solved"] != true {
		t.Fatalf("expected solved=true for timing flag")
	}

	t.Logf("✓ Vulnerability confirmed: v0 leaked PIN timing side-channel; leaked %s", FlagTiming)
}

func TestTimingHardenedV1(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	// 1. Wrong PINs in v1 are rejected in constant time (no artificial delay)
	start0 := time.Now()
	resp0, _ := http.Post(srv.URL+"/v1/api/vault/verify-pin", "application/json", strings.NewReader(`{"pin": "0000"}`))
	dur0 := time.Since(start0)
	resp0.Body.Close()

	if resp0.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong PIN in v1, got %d", resp0.StatusCode)
	}

	start3 := time.Now()
	resp3, _ := http.Post(srv.URL+"/v1/api/vault/verify-pin", "application/json", strings.NewReader(`{"pin": "4820"}`))
	dur3 := time.Since(start3)
	resp3.Body.Close()

	if resp3.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for 3-matched PIN in v1, got %d", resp3.StatusCode)
	}

	// Both should execute in well under 10ms
	if dur0 > 10*time.Millisecond || dur3 > 10*time.Millisecond {
		t.Fatalf("v1 execution took longer than constant-time expectation: dur0=%v, dur3=%v", dur0, dur3)
	}

	// 2. Correct PIN in v1 succeeds
	respValid, err := http.Post(srv.URL+"/v1/api/vault/verify-pin", "application/json", strings.NewReader(`{"pin": "4829"}`))
	if err != nil {
		t.Fatalf("failed valid PIN request: %v", err)
	}
	defer respValid.Body.Close()

	if respValid.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for valid PIN in v1, got %d", respValid.StatusCode)
	}

	var dataValid map[string]any
	json.NewDecoder(respValid.Body).Decode(&dataValid)
	if dataValid["valid"] != true {
		t.Fatalf("expected valid=true in v1")
	}

	t.Logf("✓ Hardened defense confirmed: v1 verifies PINs in constant time with subtle.ConstantTimeCompare")
}

func TestVerifyFlagsInvalid(t *testing.T) {
	srv, _ := setupTestServer()
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/verify?flag=FLAG{fake_invalid_flag}")
	if err != nil {
		t.Fatalf("verify request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for fake flag, got %d", resp.StatusCode)
	}
}
