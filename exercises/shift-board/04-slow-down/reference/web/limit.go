package web

import (
	"io"
	"maps"
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// A bucket belongs to one client address.
type bucket struct {
	tokens float64   // requests it may still make
	at     time.Time // when tokens was last worked out
}

// Limit gives every client address a bucket of perMinute tokens, refilled at
// perMinute tokens a minute. A request without a token gets 429. perMinute is
// at least 1. now tells the time, so a test can use a clock of its own.
func Limit(perMinute int, now func() time.Time, next http.Handler) http.Handler {
	full := float64(perMinute)
	perSecond := full / 60

	var mu sync.Mutex // guards everything below
	buckets := map[string]*bucket{}
	swept := now()

	// take spends one token of a client. Without one, it returns how many
	// seconds the client has to wait for it.
	take := func(client string) (wait int) {
		mu.Lock()
		defer mu.Unlock()
		t := now()
		if t.Sub(swept) > time.Minute {
			// After a minute of quiet a bucket is full, the same as a new one.
			// Without this the map would keep every address it ever saw.
			maps.DeleteFunc(buckets, func(_ string, b *bucket) bool { return t.Sub(b.at) > time.Minute })
			swept = t
		}
		b, ok := buckets[client]
		if !ok {
			b = &bucket{tokens: full, at: t}
			buckets[client] = b
		}
		b.tokens = min(full, b.tokens+t.Sub(b.at).Seconds()*perSecond)
		b.at = t
		if b.tokens < 1 {
			return int(math.Ceil((1 - b.tokens) / perSecond))
		}
		b.tokens--
		return 0
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// RemoteAddr is address:port, and the port is new for every connection.
		client, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			client = r.RemoteAddr
		}
		if wait := take(client); wait > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(wait))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			io.WriteString(w, `{"error":"too many requests"}`+"\n")
			return
		}
		next.ServeHTTP(w, r)
	})
}
