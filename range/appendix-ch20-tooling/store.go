package toolingrange

import (
	"sync"
	"time"
)

const (
	FlagAuthz = "FLAG{authz_matrix_fuzzer_discovered_idor_8201}"
	FlagProbe = "FLAG{adaptive_prober_discovered_hidden_admin_1942}"

	TokenAlice = "tok_alice_101"
	TokenBob   = "tok_bob_441"
)

type User struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Tenant string `json:"tenant"`
	Token  string `json:"token"`
}

type Document struct {
	ID         string `json:"id"`
	OwnerID    string `json:"owner_id"`
	Tenant     string `json:"tenant"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	SecretFlag string `json:"secret_flag,omitempty"`
}

type DiagnosticReport struct {
	Status             string         `json:"status"`
	Service            string         `json:"service"`
	Environment        string         `json:"environment"`
	Version            string         `json:"version"`
	SystemReport       map[string]any `json:"system_report"`
	AdminDiagnosticKey string         `json:"admin_diagnostic_key"`
}

// TokenBucketRateLimiter implements a leaky token bucket to pace internal scans
type TokenBucketRateLimiter struct {
	mu       sync.Mutex
	capacity float64
	tokens   float64
	refill   float64 // tokens per second
	last     time.Time
}

func NewTokenBucketRateLimiter(capacity float64, refillPerSec float64) *TokenBucketRateLimiter {
	return &TokenBucketRateLimiter{
		capacity: capacity,
		tokens:   capacity,
		refill:   refillPerSec,
		last:     time.Now(),
	}
}

func (tb *TokenBucketRateLimiter) Allow() bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(tb.last).Seconds()
	tb.last = now

	tb.tokens += elapsed * tb.refill
	if tb.tokens > tb.capacity {
		tb.tokens = tb.capacity
	}

	if tb.tokens >= 1.0 {
		tb.tokens -= 1.0
		return true
	}
	return false
}

func (tb *TokenBucketRateLimiter) Reset() {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.tokens = tb.capacity
	tb.last = time.Now()
}

type Store struct {
	mu          sync.RWMutex
	users       map[string]User
	documents   map[string]Document
	rateLimiter *TokenBucketRateLimiter
}

func NewStore() *Store {
	s := &Store{
		users: map[string]User{
			TokenAlice: {
				ID:     "alice",
				Name:   "Alice (Security Lead)",
				Tenant: "Tenant A",
				Token:  TokenAlice,
			},
			TokenBob: {
				ID:     "bob",
				Name:   "Bob (Third-Party Contractor)",
				Tenant: "Tenant B",
				Token:  TokenBob,
			},
		},
		rateLimiter: NewTokenBucketRateLimiter(5.0, 5.0),
	}
	s.Reset()
	return s
}

func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.documents = map[string]Document{
		"doc_alice_99": {
			ID:         "doc_alice_99",
			OwnerID:    "alice",
			Tenant:     "Tenant A",
			Title:      "Q3 SOC2 Compliance Audit & Cryptographic Key Vault",
			Content:    "CONFIDENTIAL TENANT A: Zero-knowledge proofs and compliance matrix. Flag leak included.",
			SecretFlag: FlagAuthz,
		},
		"doc_bob_202": {
			ID:         "doc_bob_202",
			OwnerID:    "bob",
			Tenant:     "Tenant B",
			Title:      "Tenant B Public Vendor Documentation",
			Content:    "Standard public vendor onboarding checklist and integration milestone docs.",
			SecretFlag: "",
		},
	}

	if s.rateLimiter != nil {
		s.rateLimiter.Reset()
	}
}

func (s *Store) Authenticate(token string) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[token]
	return u, ok
}

// GetDocumentV0 looks up the document by ID without verifying caller ownership.
// This introduces the multi-tenant IDOR vulnerability and existence oracle.
func (s *Store) GetDocumentV0(id string) (Document, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	doc, ok := s.documents[id]
	return doc, ok
}

// GetDocumentV1 enforces strict object ownership (WHERE id = ? AND owner_id = ?).
// Foreign documents return false uniformly, eliminating both the IDOR and the existence oracle.
func (s *Store) GetDocumentV1(id string, callerID string) (Document, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	doc, ok := s.documents[id]
	if !ok || doc.OwnerID != callerID {
		return Document{}, false
	}
	return doc, true
}

func (s *Store) AllowInternalV0() bool {
	return s.rateLimiter.Allow()
}

func (s *Store) GetDiagnostics() DiagnosticReport {
	return DiagnosticReport{
		Status:      "healthy",
		Service:     "internal-admin-diagnostics",
		Environment: "production-eu-west-range",
		Version:     "v2.4.1",
		SystemReport: map[string]any{
			"goroutines":     16,
			"memory_alloc":   "4.8MB",
			"uptime_seconds": 7240,
		},
		AdminDiagnosticKey: FlagProbe,
	}
}
