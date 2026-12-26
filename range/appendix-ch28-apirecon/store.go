package apireconrange

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
)

const (
	FlagRateLimit = "FLAG{x_forwarded_for_rate_limit_bypass_7721}"
	FlagOracle    = "FLAG{binary_search_filter_oracle_extracted_5502}"
	SecretPIN     = "742"
	SecretAdminID = "usr_sec_9941"
	MaxAttempts   = 5
)

var (
	ErrRateLimitExceeded = errors.New("rate limit exceeded: maximum 5 attempts per client identifier")
	ErrInvalidPIN        = errors.New("invalid recovery PIN")
	ErrAccountNotFound   = errors.New("account not found")
	ErrRangeDisallowed   = errors.New("range operators disallowed on identity fields")
)

type AccountRecord struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	Status    string `json:"status"`
	SecretKey string `json:"secret_key,omitempty"`
}

type Store struct {
	mu sync.Mutex

	// Rate limiter buckets mapping client IP / identifier to attempt counts
	v0Buckets map[string]int
	v1Buckets map[string]int

	// In-memory accounts
	accounts map[string]AccountRecord
}

func NewStore() *Store {
	s := &Store{
		v0Buckets: make(map[string]int),
		v1Buckets: make(map[string]int),
		accounts:  make(map[string]AccountRecord),
	}
	s.initAccounts()
	return s
}

func (s *Store) initAccounts() {
	// Secret admin account record targeted by binary search filter oracle
	s.accounts[SecretAdminID] = AccountRecord{
		ID:        SecretAdminID,
		Username:  "secops_master_admin",
		Email:     "secops-admin@internal.vault",
		Role:      "cluster_superadmin",
		Status:    "active",
		SecretKey: FlagOracle,
	}

	// Normal accounts present in the directory
	s.accounts["usr_0001"] = AccountRecord{
		ID:       "usr_0001",
		Username: "alice_developer",
		Email:    "alice@corp.internal",
		Role:     "developer",
		Status:   "active",
	}
	s.accounts["usr_0042"] = AccountRecord{
		ID:       "usr_0042",
		Username: "bob_devops",
		Email:    "bob@corp.internal",
		Role:     "operations",
		Status:   "active",
	}
	s.accounts["usr_0137"] = AccountRecord{
		ID:       "usr_0137",
		Username: "charlie_qa",
		Email:    "charlie@corp.internal",
		Role:     "qa_engineer",
		Status:   "active",
	}
}

// Reset resets rate limiter buckets and attempt counters.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.v0Buckets = make(map[string]int)
	s.v1Buckets = make(map[string]int)
}

// V0VerifyPIN checks the PIN using v0 rate limiting state.
// If attempts >= MaxAttempts, returns ErrRateLimitExceeded.
// If PIN matches SecretPIN, returns true, attempts, nil.
// If PIN is wrong, increments attempt count and returns false, attempts, ErrInvalidPIN.
func (s *Store) V0VerifyPIN(clientIdentifier, pin string) (bool, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	attempts := s.v0Buckets[clientIdentifier]
	if attempts >= MaxAttempts {
		return false, attempts, ErrRateLimitExceeded
	}

	if pin == SecretPIN {
		return true, attempts, nil
	}

	s.v0Buckets[clientIdentifier]++
	return false, s.v0Buckets[clientIdentifier], ErrInvalidPIN
}

// V1VerifyPIN checks the PIN using v1 rate limiting state.
func (s *Store) V1VerifyPIN(clientIdentifier, pin string) (bool, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	attempts := s.v1Buckets[clientIdentifier]
	if attempts >= MaxAttempts {
		return false, attempts, ErrRateLimitExceeded
	}

	if pin == SecretPIN {
		return true, attempts, nil
	}

	s.v1Buckets[clientIdentifier]++
	return false, s.v1Buckets[clientIdentifier], ErrInvalidPIN
}

// FilterAccountsV0 filters accounts matching given criteria.
// Supports id_gt (and optional id_gte, id_lt, id_lte, prefix, role).
// If exact id is provided, returns the single account record.
func (s *Store) FilterAccountsV0(idExact, idGt, idLt, prefix, role string) (bool, int, *AccountRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if idExact != "" {
		if acc, ok := s.accounts[idExact]; ok {
			return true, 1, &acc
		}
		return false, 0, nil
	}

	count := 0
	for _, acc := range s.accounts {
		if prefix != "" && !strings.HasPrefix(acc.ID, prefix) {
			continue
		}
		if role != "" && acc.Role != role {
			continue
		}
		if idGt != "" && !(acc.ID > idGt) {
			continue
		}
		if idLt != "" && !(acc.ID < idLt) {
			continue
		}
		count++
	}

	return count > 0, count, nil
}

// GetAccountByID returns an account record by exact ID.
func (s *Store) GetAccountByID(id string) (*AccountRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.accounts[id]
	if !ok {
		return nil, false
	}
	return &acc, true
}

// ExtractV0ClientIP extracts IP from X-Forwarded-For or X-Real-IP,
// falling back to r.RemoteAddr. Flaw: trusts spoofable client headers.
func ExtractV0ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		ip := strings.TrimSpace(parts[0])
		if ip != "" {
			return ip
		}
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		ip := strings.TrimSpace(xri)
		if ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

// ExtractV1ClientIP extracts IP strictly from r.RemoteAddr,
// completely ignoring any client-supplied headers.
// For IPv6 addresses, it aggregates them into /64 blocks to prevent subnet rotation bypasses.
func ExtractV1ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return host
	}
	if ip4 := ip.To4(); ip4 != nil {
		return ip4.String()
	}
	// IPv6: aggregate into /64 block
	mask := net.CIDRMask(64, 128)
	masked := ip.Mask(mask)
	return masked.String() + "/64"
}
