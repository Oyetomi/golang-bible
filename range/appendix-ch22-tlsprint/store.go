package tlsprintrange

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"os"
	"sync"
	"time"
)

const (
	FlagNaiveUA = "FLAG{naive_user_agent_spoof_bypassed_4189}"
	FlagJA3     = "FLAG{ja3_browser_impersonation_success_6301}"

	// TargetChromeJA3 is the canonical Chrome JA3 string required to pass the deep TLS gate
	TargetChromeJA3 = "771,4865-4866-4867,0-23-65281-10-11-35-16-5-13-18-51-45-43-27-17513-21,29-23-24,0"
	// TargetChromeJA3Hash is the MD5 digest of TargetChromeJA3
	TargetChromeJA3Hash = "92f093eb913d77ac295275ad4452d769"

	// ProxySecretHeader is the shared-secret header the simulated TLS-terminating
	// edge injects when it forwards a request to the origin. The secret proves the
	// fingerprint assertion on FingerprintHeader came from the trusted proxy hop,
	// not from the client.
	ProxySecretHeader = "X-Edge-Auth"
	// FingerprintHeader is where the simulated edge places the JA3 fingerprint it
	// computed from the real ClientHello.
	FingerprintHeader = "X-Client-JA3"
	// DefaultProxySecret is used when TLS_PROXY_SECRET is not set. It exists so the
	// loopback range runs out of the box; a real deployment must set the env var.
	DefaultProxySecret = "meridian-edge-dev-secret"
)

// ProxySecretFromEnv returns the configured proxy<->origin shared secret.
func ProxySecretFromEnv() string {
	if v := os.Getenv("TLS_PROXY_SECRET"); v != "" {
		return v
	}
	return DefaultProxySecret
}

// ThreatIndicator represents a threat intelligence entry served by the API.
type ThreatIndicator struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	Value       string    `json:"value"`
	ThreatLevel string    `json:"threat_level"`
	Confidence  int       `json:"confidence"`
	FirstSeen   time.Time `json:"first_seen"`
	Description string    `json:"description"`
}

// ClientTLSInfo stores the TLS ClientHello properties captured during the handshake.
type ClientTLSInfo struct {
	RemoteAddr      string
	CipherSuites    []uint16
	SupportedCurves []tls.CurveID
	HasGREASE       bool
	IsGoClient      bool
	RecordedAt      time.Time
}

// Store maintains threat intelligence records and in-memory TLS client fingerprints.
type Store struct {
	mu          sync.RWMutex
	feedItems   []ThreatIndicator
	tlsClients  map[string]ClientTLSInfo
	proxySecret string
}

// defaultThreatFeed returns standard threat intelligence indicators.
func defaultThreatFeed() []ThreatIndicator {
	now := time.Now().UTC()
	return []ThreatIndicator{
		{
			ID:          "ind_c2_meridian_9918",
			Type:        "C2_INFRASTRUCTURE",
			Value:       "198.51.100.42",
			ThreatLevel: "HIGH",
			Confidence:  94,
			FirstSeen:   now.Add(-48 * time.Hour),
			Description: "Cobalt Strike malleable C2 listener masquerading as internal bank gateway",
		},
		{
			ID:          "ind_ja3_malware_bot_3321",
			Type:        "TLS_FINGERPRINT",
			Value:       "6734f374316702213794406240213821",
			ThreatLevel: "CRITICAL",
			Confidence:  98,
			FirstSeen:   now.Add(-24 * time.Hour),
			Description: "Malicious credential stuffing bot fingerprint (Go-http-client with spoofed UA)",
		},
		{
			ID:          "ind_domain_phish_7419",
			Type:        "PHISHING_HOST",
			Value:       "auth.meridian-bank-login.secure-portal.evil",
			ThreatLevel: "CRITICAL",
			Confidence:  99,
			FirstSeen:   now.Add(-12 * time.Hour),
			Description: "Targeted spear-phishing credential harvester cloning corporate SSO portal",
		},
	}
}

// NewStore initializes an in-memory Store with the default threat intelligence feed
// and the proxy secret from TLS_PROXY_SECRET (falling back to DefaultProxySecret).
func NewStore() *Store {
	return NewStoreWithSecret(ProxySecretFromEnv())
}

// NewStoreWithSecret initializes a Store with an explicit proxy<->origin secret.
func NewStoreWithSecret(secret string) *Store {
	return &Store{
		feedItems:   defaultThreatFeed(),
		tlsClients:  make(map[string]ClientTLSInfo),
		proxySecret: secret,
	}
}

// ProxySecret returns the shared secret the simulated edge must present.
func (s *Store) ProxySecret() string {
	return s.proxySecret
}

// Reset clears recorded TLS clients and restores the default threat intelligence feed.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feedItems = defaultThreatFeed()
	s.tlsClients = make(map[string]ClientTLSInfo)
}

// GetFeed returns a snapshot of the current threat feed items.
func (s *Store) GetFeed() []ThreatIndicator {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]ThreatIndicator, len(s.feedItems))
	copy(items, s.feedItems)
	return items
}

// IsGREASE reports whether a uint16 is one of the 16 reserved GREASE values (RFC 8701).
// Pattern: both bytes are equal and the low nibble of each is 0xa (0x0a0a, 0x1a1a, ... 0xfafa).
func IsGREASE(v uint16) bool {
	return v&0x0f0f == 0x0a0a && byte(v>>8) == byte(v)
}

// StripGREASE removes RFC 8701 GREASE values from an ordered uint16 slice.
func StripGREASE(xs []uint16) []uint16 {
	out := make([]uint16, 0, len(xs))
	for _, x := range xs {
		if !IsGREASE(x) {
			out = append(out, x)
		}
	}
	return out
}

// isGoCryptoTLS inspects cipher suites to check if they match standard Go crypto/tls defaults:
// lacks GREASE, and begins with default Go TLS 1.3 ciphers (0x1301, 0x1302, 0x1303).
func isGoCryptoTLS(ciphers []uint16, hasGrease bool) bool {
	if hasGrease {
		return false
	}
	if len(ciphers) >= 3 && ciphers[0] == 0x1301 && ciphers[1] == 0x1302 && ciphers[2] == 0x1303 {
		return true
	}
	return false
}

// RecordClientHello inspects and records the client's TLS handshake properties.
func (s *Store) RecordClientHello(chi *tls.ClientHelloInfo) {
	if chi == nil || chi.Conn == nil {
		return
	}
	remoteAddr := chi.Conn.RemoteAddr().String()

	hasGrease := false
	for _, c := range chi.CipherSuites {
		if IsGREASE(c) {
			hasGrease = true
			break
		}
	}
	if !hasGrease {
		for _, curve := range chi.SupportedCurves {
			if IsGREASE(uint16(curve)) {
				hasGrease = true
				break
			}
		}
	}

	isGo := isGoCryptoTLS(chi.CipherSuites, hasGrease)

	info := ClientTLSInfo{
		RemoteAddr:      remoteAddr,
		CipherSuites:    chi.CipherSuites,
		SupportedCurves: chi.SupportedCurves,
		HasGREASE:       hasGrease,
		IsGoClient:      isGo,
		RecordedAt:      time.Now(),
	}

	s.mu.Lock()
	s.tlsClients[remoteAddr] = info
	// Also index by host (IP) as fallback if port is modified by proxy
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		s.tlsClients[host] = info
	}
	s.mu.Unlock()
}

// GetClientTLS retrieves the recorded TLS handshake properties for a given client address.
func (s *Store) GetClientTLS(remoteAddr string) (ClientTLSInfo, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// 1. Direct match by IP:Port
	if info, exists := s.tlsClients[remoteAddr]; exists {
		return info, true
	}

	// 2. Fallback match by host IP
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		if info, exists := s.tlsClients[host]; exists {
			return info, true
		}
	}

	return ClientTLSInfo{}, false
}

// GenerateSelfSignedCert generates an in-memory ECDSA self-signed certificate for localhost/127.0.0.1.
// No certificate or key files are written to disk.
func GenerateSelfSignedCert() (tls.Certificate, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}

	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialNumberLimit)
	if err != nil {
		return tls.Certificate{}, err
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization:  []string{"TLS Fingerprint Practice Range"},
			CommonName:    "127.0.0.1",
			Country:       []string{"US"},
			Locality:      []string{"Local"},
			StreetAddress: []string{"Loopback"},
		},
		NotBefore:             time.Now().Add(-1 * time.Hour),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.IPv6loopback},
		DNSNames:              []string{"localhost", "127.0.0.1"},
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}

	cert := tls.Certificate{
		Certificate: [][]byte{derBytes},
		PrivateKey:  priv,
	}
	return cert, nil
}
