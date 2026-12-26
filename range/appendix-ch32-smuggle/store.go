package smugglerange

import (
	"sync"
	"time"
)

const (
	FlagPoison  = "FLAG{cache_poisoning_unkeyed_host_5914}"
	FlagSmuggle = "FLAG{smuggle_cl_te_pipeline_desync_4921}"
)

type CachedResponse struct {
	StatusCode int
	Headers    map[string]string
	Body       string
	CachedAt   time.Time
}

type Store struct {
	mu           sync.RWMutex
	cache        map[string]CachedResponse
	trustedHosts map[string]bool
}

func NewStore() *Store {
	return &Store{
		cache: make(map[string]CachedResponse),
		trustedHosts: map[string]bool{
			"meridian.bank":     true,
			"app.meridian.bank": true,
			"127.0.0.1:8632":    true,
			"localhost:8632":    true,
		},
	}
}

func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache = make(map[string]CachedResponse)
}

func (s *Store) GetCache(key string) (CachedResponse, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, found := s.cache[key]
	return entry, found
}

func (s *Store) SetCache(key string, resp CachedResponse) {
	s.mu.Lock()
	defer s.mu.Unlock()
	resp.CachedAt = time.Now()
	s.cache[key] = resp
}

func (s *Store) IsTrustedHost(host string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.trustedHosts[host]
}
