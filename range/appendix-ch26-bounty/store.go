package bounty

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrInsufficientBalance = errors.New("insufficient balance")
	ErrForbiddenAddress    = errors.New("SSRF protection: private, loopback, or link-local destination blocked")
)

const (
	FlagRace = "FLAG{toctou_race_balance_overrun_9412}"
	FlagSSRF = "FLAG{ssrf_imds_v1_stolen_iam_creds_8130}"
)

type Store struct {
	mu sync.Mutex

	// v0 state (deliberately unprotected to exhibit TOCTOU races)
	v0Balance   int64
	v0Overdraws int64

	// v1 state (atomic / mutex guarded)
	v1Balance int64

	// Metadata token cache for IMDSv2
	metadataTokens map[string]time.Time
}

func NewStore() *Store {
	return &Store{
		v0Balance:      10, // $10 start: withdrawing $10 multiple times concurrently demonstrates overrun
		v1Balance:      10,
		metadataTokens: make(map[string]time.Time),
	}
}

// Reset resets balances to initial state for testing
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.v0Balance = 10
	s.v0Overdraws = 0
	s.v1Balance = 10
}

// V0Withdraw exhibits the classic check-then-act (TOCTOU) vulnerability.
// It checks balance, experiences simulated network or DB latency, then deducts.
func (s *Store) V0Withdraw(amount int64) (int64, string, error) {
	// Step 1: Read and check (unlocked)
	current := atomic.LoadInt64(&s.v0Balance)
	if current < amount {
		return current, "", ErrInsufficientBalance
	}

	// Step 2: Simulated database or payment gateway I/O latency window (15ms).
	// Concurrent requests will pass Step 1 while this request is sleeping.
	time.Sleep(15 * time.Millisecond)

	// Step 3: Deduct without atomic verification
	remaining := atomic.AddInt64(&s.v0Balance, -amount)

	var flag string
	if remaining < 0 {
		atomic.AddInt64(&s.v0Overdraws, 1)
		flag = FlagRace
	}

	return remaining, flag, nil
}

// V1Withdraw is the safe, atomic implementation.
// It holds a mutex lock across check-and-deduct, ensuring no interleaved operations.
func (s *Store) V1Withdraw(amount int64) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.v1Balance < amount {
		return s.v1Balance, ErrInsufficientBalance
	}

	s.v1Balance -= amount
	return s.v1Balance, nil
}

// IsBlockedIP inspects an IP against loopback, link-local (cloud metadata 169.254.x.x),
// and private RFC 1918 networks.
func IsBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}

	// Check RFC 1918 private ranges
	privateCIDRs := []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"::1/128",
		"fc00::/7",
		"fe80::/10",
	}

	for _, cidr := range privateCIDRs {
		_, block, err := net.ParseCIDR(cidr)
		if err == nil && block.Contains(ip) {
			return true
		}
	}

	return false
}

// SafeHTTPClient creates an http.Client whose dialer resolves IPs and blocks
// private/link-local/loopback destinations before connecting, preventing DNS rebinding.
func SafeHTTPClient() *http.Client {
	dialer := &net.Dialer{
		Timeout: 3 * time.Second,
	}

	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}

			ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}

			for _, ip := range ips {
				if IsBlockedIP(ip) {
					return nil, ErrForbiddenAddress
				}
			}

			if len(ips) == 0 {
				return nil, errors.New("no IP addresses resolved")
			}

			// Pin connection directly to the verified resolved IP to defeat DNS rebinding
			pinnedAddr := net.JoinHostPort(ips[0].String(), port)
			return dialer.DialContext(ctx, network, pinnedAddr)
		},
		ResponseHeaderTimeout: 5 * time.Second,
	}

	return &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			// Re-verify destination on redirect
			host := req.URL.Hostname()
			ips, err := net.LookupIP(host)
			if err != nil {
				return err
			}
			for _, ip := range ips {
				if IsBlockedIP(ip) {
					return ErrForbiddenAddress
				}
			}
			return nil
		},
	}
}

// ValidateTargetURL parses and verifies URL scheme and hostname.
func ValidateTargetURL(target string) (*url.URL, error) {
	u, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, errors.New("unsupported protocol scheme (only http/https permitted)")
	}
	return u, nil
}
