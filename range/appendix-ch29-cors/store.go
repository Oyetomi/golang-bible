package corsrange

import (
	"errors"
	"net/url"
	"strings"
	"sync"
)

const (
	FlagCORS           = "FLAG{cors_credentialed_data_theft_8491}"
	ValidSessionCookie = "session_token=sess_victim_99182"
)

var (
	ErrUnauthorized = errors.New("unauthorized: missing or invalid session cookie")
	ErrUntrustedOrigin = errors.New("forbidden: origin not permitted by CORS policy")
)

type AccountProfile struct {
	AccountID      string `json:"account_id"`
	Owner          string `json:"owner"`
	Email          string `json:"email"`
	RoutingNumber  string `json:"routing_number"`
	Balance        string `json:"account_balance"`
	APISecretKey   string `json:"api_secret_key"`
	Status         string `json:"status"`
}

type Store struct {
	mu            sync.RWMutex
	trustedOrigins map[string]bool
	victimProfile AccountProfile
}

func NewStore() *Store {
	return &Store{
		trustedOrigins: map[string]bool{
			"https://meridian.bank":     true,
			"https://app.meridian.bank": true,
		},
		victimProfile: AccountProfile{
			AccountID:     "acc-meridian-9921",
			Owner:         "Alice Sterling (Executive)",
			Email:         "alice.sterling@meridian.bank",
			RoutingNumber: "12200049",
			Balance:       "$142,500.00",
			APISecretKey:  FlagCORS,
			Status:        "active",
		},
	}
}

// IsTrustedOrigin returns true only for exact matches in the allowlist.
// Naive suffix matching (e.g. strings.HasSuffix(origin, "meridian.bank")) is avoided
// because it permits bypasses like "https://meridian.bank.attacker.com".
func (s *Store) IsTrustedOrigin(origin string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Parse origin to normalize scheme, host, and port
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}

	norm := strings.ToLower(u.Scheme + "://" + u.Host)
	return s.trustedOrigins[norm]
}

func (s *Store) GetProfile() AccountProfile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.victimProfile
}
