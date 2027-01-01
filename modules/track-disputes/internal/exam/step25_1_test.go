package exam

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAnswerOf(t *testing.T) {
	for _, c := range []struct {
		status int
		want   Answer
		why    string
	}{
		{201, Yes, "a dispute was opened, and the caller has its number"},
		{200, Yes, "the evidence was taken"},
		{404, No, "there is no such dispute"},
		{409, No, "the program looked at the request and refused it"},
		{422, No, "an amount of zero was refused"},
		{500, Unknown, "something broke in the program, perhaps after the commit"},
		{502, Unknown, "a proxy in front of the program got no answer from it"},
		{504, Unknown, "a proxy gave up waiting, and the program may still be working"},
	} {
		t.Run(http.StatusText(c.status)+": "+c.why, func(t *testing.T) {
			if got := AnswerOf(c.status, nil); got != c.want {
				t.Errorf("AnswerOf(%d, nil) = %q; want %q, because %s", c.status, got, c.want, c.why)
			}
		})
	}
	// ask sends a real request, so that the errors are the ones that http.Client makes.
	ask := func(t *testing.T, url string) Answer {
		t.Helper()
		client := http.Client{Timeout: 200 * time.Millisecond}
		res, err := client.Post(url, "application/json", nil)
		if err == nil {
			_, _ = io.Copy(io.Discard, res.Body)
			res.Body.Close()
			t.Fatalf("the server gave the answer %s; this test needs one that gives none", res.Status)
		}
		return AnswerOf(0, err)
	}
	t.Run("nobody listens at the address, so nobody has heard the request", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		url := "http://" + ln.Addr().String()
		ln.Close()
		if got := ask(t, url); got != No {
			t.Errorf("the connection was refused, and AnswerOf said %q; want %q", got, No)
		}
	})
	t.Run("the program did the work and died before it could answer", func(t *testing.T) {
		done := false
		s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			done = true
			panic(http.ErrAbortHandler) // the connection closes without a word
		}))
		defer s.Close()
		if got := ask(t, s.URL); got != Unknown {
			t.Errorf("the request arrived (%t), no answer came, and AnswerOf said %q; want %q", done, got, Unknown)
		}
	})
	t.Run("the caller lost patience, and the program is still working", func(t *testing.T) {
		s := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			<-r.Context().Done()
		}))
		defer s.Close()
		if got := ask(t, s.URL); got != Unknown {
			t.Errorf("no answer came in time, and AnswerOf said %q; want %q", got, Unknown)
		}
	})
	t.Run("an error that nobody expected is no proof of anything", func(t *testing.T) {
		if got := AnswerOf(0, errors.Join(context.Canceled)); got != Unknown {
			t.Errorf("the request was given up, and AnswerOf said %q; want %q", got, Unknown)
		}
	})
}
