package web_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"shiftboard/web"
)

const (
	perMinute = 15 // one token every 4 seconds
	phone     = "192.0.2.1:50001"
	laptop    = "192.0.2.2:50001"
)

// A limited is a handler behind Limit, with a clock that only the test moves.
type limited struct {
	http.Handler
	time    time.Time
	reached atomic.Int64 // requests that got through to the handler
}

func newLimited() *limited {
	l := &limited{time: time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)}
	l.Handler = web.Limit(perMinute, func() time.Time { return l.time }, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.reached.Add(1)
	}))
	return l
}

// wait moves the clock. The extra millisecond forgives rounding.
func (l *limited) wait(d time.Duration) { l.time = l.time.Add(d + time.Millisecond) }

func (l *limited) from(address string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "/shifts", nil)
	req.RemoteAddr = address
	res := httptest.NewRecorder()
	l.ServeHTTP(res, req)
	return res
}

// passed sends n requests at one moment and returns how many got a 200.
func (l *limited) passed(address string, n int) (passed int) {
	for range n {
		if l.from(address).Code == 200 {
			passed++
		}
	}
	return passed
}

func TestLimit(t *testing.T) {
	t.Run("a full bucket is good for perMinute requests", func(t *testing.T) {
		if got := newLimited().passed(phone, perMinute); got != perMinute {
			t.Errorf("the limit is %d a minute, but only %d of the first %d requests got through", perMinute, got, perMinute)
		}
	})
	t.Run("the next request gets 429 and goes no further", func(t *testing.T) {
		l := newLimited()
		l.passed(phone, perMinute)
		if got := l.from(phone).Code; got != 429 {
			t.Errorf("request %d in the same moment was answered %d, want 429", perMinute+1, got)
		}
		if got := l.reached.Load(); got != perMinute {
			t.Errorf("next was called %d times, want %d", got, perMinute)
		}
	})
	t.Run("waiting as long as Retry-After says is enough", func(t *testing.T) {
		l := newLimited()
		l.passed(phone, perMinute)
		after := header(l.from(phone), "Retry-After")
		seconds, err := strconv.Atoi(after)
		if err != nil || seconds < 1 || seconds > 60 {
			t.Fatalf("the bucket is empty and Retry-After is %q, want whole seconds: \"4\", because %d tokens a minute is one every 4 seconds", after, perMinute)
		}
		l.wait(time.Duration(seconds) * time.Second)
		if got := l.from(phone).Code; got != 200 {
			t.Errorf("Retry-After said %d seconds, but the request after that wait was answered %d, want 200", seconds, got)
		}
	})
	t.Run("tokens come back one by one and not all at once", func(t *testing.T) {
		l := newLimited()
		l.passed(phone, perMinute)
		l.wait(20 * time.Second)
		if got := l.passed(phone, perMinute); got != 5 {
			t.Errorf("20 seconds after the bucket was empty %d requests got through, want 5: one for every 4 seconds", got)
		}
	})
	t.Run("a bucket never holds more than perMinute tokens", func(t *testing.T) {
		l := newLimited()
		l.passed(phone, 1)
		l.wait(40 * time.Second)
		if got := l.passed(phone, 2*perMinute); got != perMinute {
			t.Errorf("the bucket was nearly full, then came 40 quiet seconds; %d requests got through at once, want %d", got, perMinute)
		}
	})
	t.Run("one busy client doesn't use up the tokens of another", func(t *testing.T) {
		for _, two := range [][2]string{{phone, laptop}, {"[2001:db8::1]:50001", "[2001:db8::2]:50001"}} {
			l := newLimited()
			l.passed(two[0], perMinute+1)
			if got := l.from(two[1]).Code; got != 200 {
				t.Errorf("%s emptied its bucket, and then the first request from %s was answered %d, want 200", two[0], two[1], got)
			}
		}
	})
	t.Run("a new connection doesn't bring a new bucket", func(t *testing.T) {
		l := newLimited()
		l.passed(phone, perMinute)
		if got := l.from("192.0.2.1:50002").Code; got != 429 {
			t.Errorf("192.0.2.1 emptied its bucket from port 50001 and came back from port 50002; it was answered %d, want 429", got)
		}
	})
	t.Run("a hundred requests at once still find only perMinute tokens", func(t *testing.T) {
		l := newLimited()
		var wg sync.WaitGroup
		for range 100 {
			wg.Go(func() { l.from(phone) })
		}
		wg.Wait()
		if got := l.reached.Load(); got != perMinute {
			t.Errorf("%d of 100 requests at once got through, want %d", got, perMinute)
		}
	})
}
