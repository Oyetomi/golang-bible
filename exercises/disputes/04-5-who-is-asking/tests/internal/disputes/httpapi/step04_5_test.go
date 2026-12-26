package httpapi_test

import (
	"bytes"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"
)

// bearer is how a caller shows a token.
func bearer(token string) http.Header {
	return http.Header{"Authorization": {"Bearer " + token}}
}

func TestToken(t *testing.T) {
	_, digest, _ := strings.Cut(staffEntry, "=")
	strangers := []struct {
		who    string
		header http.Header
	}{
		{"somebody without a token", http.Header{}},
		{"somebody with an empty token", http.Header{"Authorization": {"Bearer "}}},
		{"somebody with a token that we don't know", bearer("open sesame")},
		{"somebody who has read the digest in our settings", bearer(digest)},
		{"somebody with a real token and one letter too many", bearer(staffToken + "A")},
		{"somebody who says Basic and not Bearer", http.Header{"Authorization": {"Basic " + staffToken}}},
		{"somebody who writes who they are into a header", http.Header{"X-Merchant-Id": {"M-4"}}},
	}
	t.Run("whoever has no token that we know gets 401 from every call", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		for _, s := range strangers {
			for _, c := range []struct{ method, path, body string }{
				{"POST", "/disputes", newDispute},
				{"POST", "/disputes", `not even JSON`},
				{"GET", "/disputes/D-1", ""},
				{"GET", "/disputes/D-99", ""},
				{"POST", "/disputes/D-1/evidence", evidence},
				{"POST", "/disputes/D-1/accept", ""},
			} {
				got := callWith(d, s.header, c.method, c.path, c.body)
				if got.status != 401 || got.json["code"] != "unauthenticated" {
					t.Errorf("%s sent %v\nwant 401 with the code \"unauthenticated\"", s.who, got)
				}
				if how := got.header.Get("WWW-Authenticate"); got.status == 401 && how != "Bearer" {
					t.Errorf("%s sent %v\nand the header WWW-Authenticate: %q; want Bearer", s.who, got, how)
				}
			}
		}
		call(d, "GET", "/disputes/D-1", "").want(t, 200, map[string]any{"status": "needs_evidence", "version": 1.0})
	})
	t.Run("GET /healthz needs no token, because a monitor has none", func(t *testing.T) {
		callWith(newDesk(), http.Header{}, "GET", "/healthz", "").want(t, 200, nil)
	})
	t.Run("a merchant reads and answers its own dispute", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		callWith(d, bearer(acmeToken), "GET", "/disputes/D-1", "").want(t, 200, map[string]any{"id": "D-1", "merchant_id": "M-4"})
		callWith(d, bearer(acmeToken), "POST", "/disputes/D-1/evidence", evidence).want(t, 200, map[string]any{"status": "evidence_sent"})
	})
	t.Run("somebody else's dispute gets the same answer as one that doesn't exist", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		for _, c := range []struct{ method, call, body string }{{"GET", "", ""}, {"POST", "/evidence", evidence}, {"POST", "/accept", ""}} {
			theirs := callWith(d, bearer(harbourToken), c.method, "/disputes/D-1"+c.call, c.body)
			nobodys := callWith(d, bearer(harbourToken), c.method, "/disputes/D-99"+c.call, c.body)
			theirs.wantRefusal(t, 404, "not_found")
			if theirs.status != nobodys.status || theirs.raw != nobodys.raw {
				t.Errorf("M-9 can tell the two apart: %v\nand %v", theirs, nobodys)
			}
		}
	})
	t.Run("what a request says about itself doesn't count, only its token", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		liar := bearer(harbourToken)
		liar.Set("X-Merchant-ID", "M-4")
		callWith(d, liar, "GET", "/disputes/D-1?merchant_id=M-4&staff=true", "").wantRefusal(t, 404, "not_found")
	})
	t.Run("a merchant who opens a dispute gets 403, because only staff can", func(t *testing.T) {
		callWith(newDesk(), bearer(acmeToken), "POST", "/disputes", newDispute).wantRefusal(t, 403, "not_allowed")
	})
	t.Run("no token ends up in our log or in an answer", func(t *testing.T) {
		var written bytes.Buffer
		log.SetOutput(&written)
		defer log.SetOutput(os.Stderr)
		d := newDesk()
		const wrong = "a-token-with-a-typing-mistake"
		written.WriteString(callWith(d, bearer(wrong), "GET", "/disputes/D-1", "").raw)
		written.WriteString(callWith(d, bearer(acmeToken), "GET", "/disputes/D-1", "").raw)
		for _, secret := range []string{wrong, acmeToken} {
			if strings.Contains(written.String(), secret) {
				t.Errorf("a token is readable in our log or in an answer:\n%s", &written)
			}
		}
	})
}
