package oauthrange

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"sync"
	"time"
)

type RegisteredClient struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	Name         string
}

type AuthCode struct {
	Code                string
	ClientID            string
	RedirectURI         string
	User                string
	CodeChallenge       string
	CodeChallengeMethod string
	State               string
	CreatedAt           time.Time
	Used                bool
	// FamilyID links every token minted from this code so a reuse-detection
	// event can revoke the whole family.
	FamilyID string
}

type Token struct {
	AccessToken  string
	TokenType    string
	RefreshToken string
	User         string
	Scope        string
	ExpiresIn    int
	FamilyID     string
	Revoked      bool
	// RefreshUsed marks a refresh token that was already rotated out (strict
	// mode). Presenting it again is reuse.
	RefreshUsed bool
}

type Store struct {
	mu            sync.RWMutex
	clients       map[string]RegisteredClient
	codes         map[string]*AuthCode
	tokens        map[string]*Token // access token -> Token
	refreshTokens map[string]*Token // refresh token -> Token
	linkedUsers   map[string]string // session -> user
}

func NewStore() *Store {
	s := &Store{}
	s.Reset()
	return s
}

func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.clients = map[string]RegisteredClient{
		"meridian-mobile-app": {
			ClientID:     "meridian-mobile-app",
			ClientSecret: "sec_live_9981240172",
			RedirectURI:  "https://app.meridian.bank/oauth/callback",
			Name:         "Meridian Banking Mobile Client",
		},
	}

	s.codes = make(map[string]*AuthCode)
	s.tokens = make(map[string]*Token)
	s.refreshTokens = make(map[string]*Token)
	s.linkedUsers = map[string]string{
		"sess_alice_active": "alice@meridian.bank",
	}
}

func (s *Store) GetClient(clientID string) (RegisteredClient, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.clients[clientID]
	return c, ok
}

// CreateCode issues an authorization code bound to the client, redirect URI,
// PKCE challenge, and state.
func (s *Store) CreateCode(clientID, redirectURI, user, challenge, method, state string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	code, err := randomToken("authcode_", 24)
	if err != nil {
		return "", err
	}
	family, err := randomToken("fam_", 12)
	if err != nil {
		return "", err
	}

	s.codes[code] = &AuthCode{
		Code:                code,
		ClientID:            clientID,
		RedirectURI:         redirectURI,
		User:                user,
		CodeChallenge:       challenge,
		CodeChallengeMethod: method,
		State:               state,
		CreatedAt:           time.Now(),
		Used:                false,
		FamilyID:            family,
	}

	return code, nil
}

// RedeemCodeLenient is the v0 exchange: no PKCE verification, no single-use
// enforcement, no reuse detection. The code can be redeemed any number of times
// and a missing/incorrect code_verifier is ignored. The bool reports whether the
// code had already been redeemed.
func (s *Store) RedeemCodeLenient(code, clientID, redirectURI, verifier string) (*Token, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ac, exists := s.codes[code]
	if !exists {
		return nil, false, errors.New("invalid or unknown authorization code")
	}
	if ac.ClientID != clientID {
		return nil, false, errors.New("client_id mismatch")
	}
	if ac.RedirectURI != redirectURI {
		return nil, false, errors.New("redirect_uri mismatch with code issuance")
	}

	reused := ac.Used
	ac.Used = true // recorded for diagnostics, but never enforced in v0
	return s.mintTokensLocked(ac), reused, nil
}

// RedeemCodeStrict is the v1 exchange: PKCE S256 is mandatory, the code is
// single-use, and a reuse attempt revokes every token minted from the code.
func (s *Store) RedeemCodeStrict(code, clientID, redirectURI, verifier string) (*Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ac, exists := s.codes[code]
	if !exists {
		return nil, errors.New("invalid or unknown authorization code")
	}
	if ac.Used {
		s.revokeFamilyLocked(ac.FamilyID)
		return nil, errors.New("authorization code already redeemed (reuse detected): all tokens minted from this code were revoked")
	}
	if ac.ClientID != clientID {
		return nil, errors.New("client_id mismatch")
	}
	if ac.RedirectURI != redirectURI {
		return nil, errors.New("redirect_uri mismatch with code issuance")
	}

	// OAuth 2.1: authorization codes for public clients require PKCE S256.
	if ac.CodeChallenge == "" {
		return nil, errors.New("PKCE required: the authorization code was issued without a code_challenge")
	}
	if ac.CodeChallengeMethod != "S256" {
		return nil, errors.New("PKCE code_challenge_method must be S256")
	}
	if verifier == "" {
		return nil, errors.New("code_verifier required (PKCE downgrade rejected)")
	}
	if !VerifyPKCE(verifier, ac.CodeChallenge, ac.CodeChallengeMethod) {
		return nil, errors.New("code_verifier does not match code_challenge")
	}

	ac.Used = true
	return s.mintTokensLocked(ac), nil
}

// RefreshLenient is the v0 refresh: no rotation and no reuse detection. The same
// refresh token mints access tokens forever; a replayed token is never noticed.
func (s *Store) RefreshLenient(refreshToken, clientID string) (*Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tok, exists := s.refreshTokens[refreshToken]
	if !exists {
		return nil, errors.New("unknown refresh token")
	}

	access, err := randomToken("mtk_live_", 32)
	if err != nil {
		return nil, err
	}
	newTok := &Token{
		AccessToken:  access,
		TokenType:    tok.TokenType,
		RefreshToken: refreshToken, // not rotated
		User:         tok.User,
		Scope:        tok.Scope,
		ExpiresIn:    tok.ExpiresIn,
		FamilyID:     tok.FamilyID,
	}
	s.tokens[access] = newTok
	return newTok, nil
}

// RefreshStrict is the v1 refresh: every use rotates the refresh token, and
// presenting a rotated-out token revokes the whole family.
func (s *Store) RefreshStrict(refreshToken, clientID string) (*Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tok, exists := s.refreshTokens[refreshToken]
	if !exists {
		return nil, errors.New("unknown or revoked refresh token")
	}
	if tok.Revoked {
		return nil, errors.New("refresh token revoked")
	}
	if tok.RefreshUsed {
		s.revokeFamilyLocked(tok.FamilyID)
		return nil, errors.New("refresh token reuse detected: the whole token family was revoked")
	}

	tok.RefreshUsed = true
	newTok := s.mintTokensLocked(&AuthCode{User: tok.User, FamilyID: tok.FamilyID})
	return newTok, nil
}

// LookupToken returns the record for an access token (tests/diagnostics).
func (s *Store) LookupToken(accessToken string) (Token, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.tokens[accessToken]
	if !ok {
		return Token{}, false
	}
	return *t, true
}

func (s *Store) mintTokensLocked(ac *AuthCode) *Token {
	access, err := randomToken("mtk_live_", 32)
	if err != nil {
		access = "mtk_live_error"
	}
	refresh, err := randomToken("mrt_live_", 32)
	if err != nil {
		refresh = "mrt_live_error"
	}

	tok := &Token{
		AccessToken:  access,
		TokenType:    "Bearer",
		RefreshToken: refresh,
		User:         ac.User,
		Scope:        "read:account write:transfer",
		ExpiresIn:    3600,
		FamilyID:     ac.FamilyID,
	}
	s.tokens[access] = tok
	s.refreshTokens[refresh] = tok
	return tok
}

// revokeFamilyLocked marks every token in the family revoked and removes the
// still-unused refresh tokens so stolen-but-rotated ones die with it.
func (s *Store) revokeFamilyLocked(familyID string) {
	for _, t := range s.tokens {
		if t.FamilyID == familyID {
			t.Revoked = true
		}
	}
	for rt, t := range s.refreshTokens {
		if t.FamilyID == familyID && !t.RefreshUsed {
			t.Revoked = true
			delete(s.refreshTokens, rt)
		}
	}
}

func randomToken(prefix string, n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// VerifyPKCE checks an RFC 7636 code_verifier against a code_challenge.
func VerifyPKCE(verifier, challenge, method string) bool {
	if method != "S256" {
		return false // OAuth 2.1 forbids 'plain'
	}
	computed := ChallengeS256(verifier)
	return hmac.Equal([]byte(computed), []byte(challenge))
}

// ChallengeS256 computes the RFC 7636 S256 code challenge for a verifier.
func ChallengeS256(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// NewState returns a fresh cryptographic state value (the per-session CSRF
// nonce stored in the oauth_state cookie by /v1/authorize).
func NewState() (string, error) {
	return randomToken("st_", 16)
}
