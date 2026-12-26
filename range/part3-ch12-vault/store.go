package vaultrange

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	FlagReplay     = "FLAG{replay_attack_unsigned_timestamp_drained_4012}"
	FlagTiming     = "FLAG{constant_time_comparison_timing_leak_7819}"
	HMACSecret     = "card_vault_secret_hmac_99182"
	CardPIN        = "4829"
	InitialBalance = 1000.00
)

var (
	ErrInsufficientFunds = errors.New("insufficient funds: card vault balance cannot be negative")
	ErrNonceReplay       = errors.New("replay detected: nonce has already been used")
)

type Store struct {
	mu         sync.RWMutex
	balance    float64
	pin        string
	hmacSecret []byte
	seenNonces map[string]time.Time
}

func NewStore() *Store {
	return &Store{
		balance:    InitialBalance,
		pin:        CardPIN,
		hmacSecret: []byte(HMACSecret),
		seenNonces: make(map[string]time.Time),
	}
}

// Reset resets the vault balance to $1,000.00 and clears the replay prevention cache.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.balance = InitialBalance
	s.pin = CardPIN
	s.hmacSecret = []byte(HMACSecret)
	s.seenNonces = make(map[string]time.Time)
}

// GetBalance returns the current card vault balance.
func (s *Store) GetBalance() float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.balance
}

// GetPIN returns the card PIN.
func (s *Store) GetPIN() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pin
}

// GetHMACSecret returns the HMAC secret key.
func (s *Store) GetHMACSecret() []byte {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hmacSecret
}

// DeductV0 deducts amount from balance without overdraft protection (allowing negative balance).
// It returns the new balance and whether the balance has been drained to or below zero.
func (s *Store) DeductV0(amount float64) (float64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.balance -= amount
	drained := s.balance <= 0
	return s.balance, drained
}

// DeductV1 validates that balance >= amount and deducts the amount safely.
func (s *Store) DeductV1(amount float64) (float64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.balance < amount {
		return s.balance, fmt.Errorf("%w (requested: $%.2f, balance: $%.2f)", ErrInsufficientFunds, amount, s.balance)
	}
	s.balance -= amount
	return s.balance, nil
}

// RecordNonce checks if the nonce has already been seen. If already present, it returns ErrNonceReplay.
// Otherwise it records the nonce and prunes expired nonces older than 60 seconds.
func (s *Store) RecordNonce(nonce string, ts time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Prune nonces older than 60 seconds
	cutoff := time.Now().Add(-60 * time.Second)
	for k, v := range s.seenNonces {
		if v.Before(cutoff) {
			delete(s.seenNonces, k)
		}
	}

	if _, exists := s.seenNonces[nonce]; exists {
		return ErrNonceReplay
	}

	s.seenNonces[nonce] = ts
	return nil
}
