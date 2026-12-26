package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
)

func TestDisputesctl(t *testing.T) {
	open := []string{"open", "M-4", "P-88", "4250", "USD", "goods_not_received"}
	send := []string{"evidence", "D-1", "courier record"}

	t.Run("open, evidence and show print the dispute that came back", func(t *testing.T) {
		url := service(t)
		do(t, url, open...).prints(t, "D-1", "needs_evidence")
		do(t, url, send...).prints(t, "D-1", "evidence_sent")
		do(t, url, "show", "D-1").prints(t, "D-1", "evidence_sent")
	})
	t.Run("a refusal is an error that carries the service's message", func(t *testing.T) {
		url := service(t)
		do(t, url, "show", "D-99").fails(t, "there is no dispute with this id")
		do(t, url, open...)
		do(t, url, send...)
		do(t, url, send...).fails(t, "evidence was already sent for this dispute")
	})
	t.Run("a refusal for wrong fields names each of them", func(t *testing.T) {
		do(t, service(t), "open", "M-4", " ", "0", "USD", "goods_not_received").fails(t, "payment_id", "amount_cents")
	})
	t.Run("a refusal with a code that came later still shows its message", func(t *testing.T) {
		url := fake(t, 409, "application/json", `{"code":"payment_refunded","message":"the payment was refunded, so there is nothing to answer"}`)
		do(t, url, send...).fails(t, "the payment was refunded, so there is nothing to answer")
	})
	t.Run("a dispute with a status and a name that came later is still shown", func(t *testing.T) {
		url := fake(t, 200, "application/json", `{"id":"D-1","merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received","status":"won","opened_at":"2027-03-01T09:00:00Z","evidence_due_at":"2027-03-08T09:00:00Z","decided_at":"2027-04-02T09:00:00Z"}`)
		do(t, url, "show", "D-1").prints(t, "D-1", "won")
	})
	t.Run("a web page from a proxy is an error that names the status", func(t *testing.T) {
		do(t, fake(t, 502, "text/html", "<h1>Bad Gateway</h1>"), "show", "D-1").fails(t, "502")
	})
	t.Run("a web page is an error, even when its status is 200", func(t *testing.T) {
		do(t, fake(t, 200, "text/html", "<h1>Please log in to the guest network</h1>"), "show", "D-1").fails(t, "200")
	})
}

// Since chapter 4 the command shows a token. In these tests it belongs to our staff.
var staffToken, staffEntry = httpapi.NewToken("staff")

// service is the real one, on a port of its own.
func service(t *testing.T) (url string) {
	tokens, err := httpapi.ParseTokens(staffEntry)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.New(disputes.NewService(memstore.New(), time.Now), tokens, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	return srv.URL
}

// fake gives one answer to everything.
func fake(t *testing.T, status int, kind, body string) (url string) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", kind)
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// A result is what one command did.
type result struct {
	command, printed string
	err              error
}

func do(t *testing.T, url string, args ...string) result {
	t.Helper()
	return doWith(t, url, staffToken, args...)
}

func doWith(t *testing.T, url, token string, args ...string) result {
	t.Helper()
	var out strings.Builder
	err := run(t.Context(), url, token, args, &out)
	return result{"disputesctl " + strings.Join(args, " "), out.String(), err}
}

func (r result) prints(t *testing.T, words ...string) {
	t.Helper()
	if r.err != nil {
		t.Errorf("%s returned the error %q; want none", r.command, r.err)
		return
	}
	for _, word := range words {
		if !strings.Contains(r.printed, word) {
			t.Errorf("%s printed %q; want the dispute, with %q in it", r.command, r.printed, word)
		}
	}
}

func (r result) fails(t *testing.T, words ...string) {
	t.Helper()
	if r.err == nil {
		t.Errorf("%s returned no error and printed %q; want an error with %q in it", r.command, r.printed, words)
		return
	}
	for _, word := range words {
		if !strings.Contains(r.err.Error(), word) {
			t.Errorf("%s returned the error %q; want %q in it", r.command, r.err, word)
		}
	}
	if r.printed != "" {
		t.Errorf("%s failed, and still printed %q", r.command, r.printed)
	}
}
