package bounty_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"bounty"
)

func newTestServer() (*bounty.Store, *httptest.Server) {
	store := bounty.NewStore()
	srv := httptest.NewServer(store.Routes())
	return store, srv
}

func TestVulnerableRaceFailsAndOverruns(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	const concurrentWorkers = 20
	var wg sync.WaitGroup
	var successes int64
	var foundFlag string
	var flagMu sync.Mutex

	payload := []byte(`{"amount": 10}`)

	for i := 0; i < concurrentWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Post(srv.URL+"/v0/withdraw", "application/json", bytes.NewReader(payload))
			if err != nil {
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				atomic.AddInt64(&successes, 1)
				var body map[string]any
				if err := json.NewDecoder(resp.Body).Decode(&body); err == nil {
					if f, ok := body["flag"].(string); ok && f != "" {
						flagMu.Lock()
						foundFlag = f
						flagMu.Unlock()
					}
				}
			}
		}()
	}

	wg.Wait()

	if successes <= 1 {
		t.Fatalf("expected vulnerable v0 to allow multiple concurrent withdrawals, but got %d", successes)
	}
	if foundFlag == "" {
		t.Fatalf("expected race condition to trigger flag %q upon negative balance, but got none", bounty.FlagRace)
	}
	t.Logf("✓ Vulnerability confirmed: %d concurrent withdrawals succeeded against a $10 balance; flag captured: %s", successes, foundFlag)
}

func TestFixedRaceSucceedsAndProtects(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	const concurrentWorkers = 30
	var wg sync.WaitGroup
	var successes int64
	var rejected int64

	payload := []byte(`{"amount": 10}`)

	for i := 0; i < concurrentWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Post(srv.URL+"/v1/withdraw", "application/json", bytes.NewReader(payload))
			if err != nil {
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				atomic.AddInt64(&successes, 1)
			} else if resp.StatusCode == http.StatusBadRequest {
				atomic.AddInt64(&rejected, 1)
			}
		}()
	}

	wg.Wait()

	if successes != 1 {
		t.Fatalf("expected exactly 1 withdrawal to succeed on $10 balance, got %d", successes)
	}
	if rejected != concurrentWorkers-1 {
		t.Fatalf("expected %d withdrawals to be rejected with 400 Bad Request, got %d", concurrentWorkers-1, rejected)
	}
	t.Logf("✓ Fix verified: exactly 1/%d withdrawal succeeded; atomic mutex prevented balance overrun", concurrentWorkers)
}

func TestVulnerableSSRFFailsAndLeaksMetadata(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	metadataURL := srv.URL + "/latest/meta-data/iam/security-credentials/production-role"
	fetchReq := map[string]string{"url": metadataURL}
	body, _ := json.Marshal(fetchReq)

	resp, err := http.Post(srv.URL+"/v0/fetch", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK from vulnerable fetcher, got %d", resp.StatusCode)
	}

	respBytes, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(respBytes, []byte(bounty.FlagSSRF)) {
		t.Fatalf("expected response to contain flag %s, got: %s", bounty.FlagSSRF, string(respBytes))
	}
	t.Logf("✓ Vulnerability confirmed: v0 fetcher leaked IAM credentials and flag: %s", bounty.FlagSSRF)
}

func TestFixedSSRFBlocksLoopbackAndProtects(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	metadataURL := srv.URL + "/latest/meta-data/iam/security-credentials/production-role"
	fetchReq := map[string]string{"url": metadataURL}
	body, _ := json.Marshal(fetchReq)

	resp, err := http.Post(srv.URL+"/v1/fetch", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden from fixed safe fetcher, got %d", resp.StatusCode)
	}

	respBytes, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(respBytes, []byte("SSRF blocked")) {
		t.Fatalf("expected SSRF blocked defense response, got: %s", string(respBytes))
	}
	t.Logf("✓ Fix verified: v1 fetcher blocked request to loopback metadata IP (%s)", string(respBytes))
}

func TestVerificationEndpoint(t *testing.T) {
	_, srv := newTestServer()
	defer srv.Close()

	// Verify race flag
	resp, err := http.Get(srv.URL + "/verify?lab=race&flag=" + bounty.FlagRace)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var res map[string]any
	json.NewDecoder(resp.Body).Decode(&res)
	if res["solved"] != true {
		t.Fatalf("expected lab race to verify as solved: %v", res)
	}

	// Verify ssrf flag
	resp, err = http.Get(srv.URL + "/verify?lab=ssrf&flag=" + bounty.FlagSSRF)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	json.NewDecoder(resp.Body).Decode(&res)
	if res["solved"] != true {
		t.Fatalf("expected lab ssrf to verify as solved: %v", res)
	}
	t.Log("✓ /verify correctly validates both flags")
}
