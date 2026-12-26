package headersrange

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"sync"
	"time"
)

const (
	FlagClickjacking = "FLAG{clickjacking_unframed_transfer_portal_6201}"
	FlagCSP          = "FLAG{csp_unsafe_inline_script_injection_9420}"
)

type UserProfile struct {
	UserID        string `json:"user_id"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	RoutingNumber string `json:"routing_number"`
	AccountNumber string `json:"account_number"`
	Balance       string `json:"balance"`
	TransferLimit string `json:"transfer_limit"`
	Role          string `json:"role"`
}

type TransferRecord struct {
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Recipient string    `json:"recipient"`
	Amount    string    `json:"amount"`
	Status    string    `json:"status"`
}

type Store struct {
	mu           sync.RWMutex
	victimUser   UserProfile
	transfers    []TransferRecord
	activeNonces map[string]time.Time
}

func defaultUser() UserProfile {
	return UserProfile{
		UserID:        "usr_meridian_alice_8492",
		Name:          "Alice Sterling",
		Email:         "alice.sterling@meridian.bank",
		RoutingNumber: "12200049",
		AccountNumber: "9918204918",
		Balance:       "$248,500.00",
		TransferLimit: "$50,000.00",
		Role:          "Executive Director",
	}
}

func NewStore() *Store {
	return &Store{
		victimUser:   defaultUser(),
		transfers:    make([]TransferRecord, 0),
		activeNonces: make(map[string]time.Time),
	}
}

func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.victimUser = defaultUser()
	s.transfers = make([]TransferRecord, 0)
	s.activeNonces = make(map[string]time.Time)
}

func (s *Store) GetUser() UserProfile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.victimUser
}

func (s *Store) RecordTransfer(recipient string, amount string) TransferRecord {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec := TransferRecord{
		ID:        fmt.Sprintf("tx_%d", time.Now().UnixNano()),
		Timestamp: time.Now().UTC(),
		Recipient: recipient,
		Amount:    amount,
		Status:    "completed",
	}
	s.transfers = append(s.transfers, rec)
	return rec
}

func (s *Store) GetTransfers() []TransferRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	copied := make([]TransferRecord, len(s.transfers))
	copy(copied, s.transfers)
	return copied
}

// GenerateNonce creates a cryptographically secure random base64 string for
// strict CSP Level 3 script execution. Nonces are single-use — the simulated
// browser consumes one when a script bound to it executes — and expired nonces
// are pruned on every generation.
func (s *Store) GenerateNonce() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// Fallback deterministic timestamp if entropy source fails
		return fmt.Sprintf("nonce-%d", time.Now().UnixNano())
	}
	nonce := base64.StdEncoding.EncodeToString(b)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(time.Now())
	s.activeNonces[nonce] = time.Now()
	return nonce
}

// nonceTTL is how long an unused nonce stays valid.
const nonceTTL = 5 * time.Minute

func (s *Store) pruneLocked(now time.Time) {
	for nonce, issued := range s.activeNonces {
		if now.Sub(issued) > nonceTTL {
			delete(s.activeNonces, nonce)
		}
	}
}

// IsValidNonce reports whether the nonce is currently active (not consumed, not expired).
func (s *Store) IsValidNonce(nonce string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, exists := s.activeNonces[nonce]
	return exists
}

// ConsumeNonce marks a nonce as used. A CSP nonce is single-use: replaying the
// same nonce in a later script must fail validation.
func (s *Store) ConsumeNonce(nonce string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.activeNonces[nonce]; !exists {
		return false
	}
	delete(s.activeNonces, nonce)
	return true
}

// ActiveNonceCount returns the number of live (unconsumed, unexpired) nonces.
func (s *Store) ActiveNonceCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.activeNonces)
}
