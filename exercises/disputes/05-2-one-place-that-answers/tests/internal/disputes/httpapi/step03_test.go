package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
)

const (
	newDispute = `{"merchant_id": "M-4", "payment_id": "P-88", "amount_cents": 4250, "currency": "USD", "reason": "goods_not_received"}`
	delivered  = "courier record: delivered 20 February to 14 Harbour Street, Flat 3, signed for"
	evidence   = `{"text": "` + delivered + `"}`
)

// Since chapter 4 the API asks who is calling. The requests of these tests come
// from Meridian's staff. step04_5_test.go has the merchants and the strangers.
var (
	staffToken, staffEntry     = httpapi.NewToken("staff")
	acmeToken, acmeEntry       = httpapi.NewToken("M-4")
	harbourToken, harbourEntry = httpapi.NewToken("M-9")
)

func tokens() httpapi.Tokens {
	all, err := httpapi.ParseTokens(staffEntry + "," + acmeEntry + "," + harbourEntry)
	if err != nil {
		panic(err)
	}
	return all
}

// A desk is the API with a clock that the test sets by hand, and a log that it can read.
type desk struct {
	http.Handler
	now time.Time
	log bytes.Buffer
}

func newDesk() *desk {
	d := &desk{now: time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)}
	service := disputes.NewService(memstore.New(), func() time.Time { return d.now })
	d.Handler = httpapi.New(service, tokens(), slog.New(slog.NewTextHandler(&d.log, nil)))
	return d
}

// due is when evidence is due for a dispute that opens now.
func (d *desk) due() time.Time { return d.now.Add(7 * 24 * time.Hour) }

// An answer is what came back, with the request that caused it.
type answer struct {
	sent   string
	status int
	header http.Header
	raw    string
	json   map[string]any // nil when the body isn't a JSON object
}

func (a answer) String() string {
	if a.raw == "" {
		return fmt.Sprintf("%s\nanswered %d with an empty body", a.sent, a.status)
	}
	return fmt.Sprintf("%s\nanswered %d with %s", a.sent, a.status, a.raw)
}

// call sends one request of our staff to the handler, without a network.
func call(h http.Handler, method, path, body string) answer {
	return callWith(h, http.Header{"Authorization": {"Bearer " + staffToken}}, method, path, body)
}

// callWith sends one request with the headers of somebody else.
func callWith(h http.Handler, header http.Header, method, path, body string) answer {
	res := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header = header
	h.ServeHTTP(res, req)
	a := answer{
		sent:   strings.TrimSpace(method + " " + path + " " + body),
		status: res.Code,
		header: res.Result().Header, // the headers as they were sent
		raw:    strings.TrimSpace(res.Body.String()),
	}
	_ = json.Unmarshal(res.Body.Bytes(), &a.json)
	return a
}

// want checks the status and some of the JSON names in the body.
func (a answer) want(t *testing.T, status int, body map[string]any) {
	t.Helper()
	ok := a.status == status
	for name, value := range body {
		ok = ok && a.json[name] == value
	}
	if !ok {
		wanted, _ := json.Marshal(body)
		t.Errorf("%v\nwant %d with %s", a, status, wanted)
	}
}

// wantRefusal checks the status, the code and the names of the wrong fields.
func (a answer) wantRefusal(t *testing.T, status int, code string, fields ...string) {
	t.Helper()
	var body struct {
		Code, Message string
		Fields        []struct{ Field, Message string }
	}
	err := json.Unmarshal([]byte(a.raw), &body)
	var got []string
	for _, f := range body.Fields {
		got = append(got, f.Field)
	}
	slices.Sort(got)
	slices.Sort(fields)
	if a.status != status || err != nil || body.Code != code || body.Message == "" || !slices.Equal(got, fields) {
		about := " and a message"
		if len(fields) > 0 {
			about = fmt.Sprintf(", a message, and an entry in \"fields\" for each of %q", fields)
		}
		t.Errorf("%v\nwant %d with the code %q%s", a, status, code, about)
	}
}

func TestAPI(t *testing.T) {
	t.Run("GET /healthz answers 200", func(t *testing.T) {
		call(newDesk(), "GET", "/healthz", "").want(t, 200, nil)
	})
	t.Run("POST /disputes opens a dispute and answers 201 with it", func(t *testing.T) {
		got := call(newDesk(), "POST", "/disputes", newDispute)
		got.want(t, 201, map[string]any{
			"id": "D-1", "merchant_id": "M-4", "payment_id": "P-88", "amount_cents": 4250.0, "currency": "USD",
			"reason": "goods_not_received", "status": "needs_evidence",
			"opened_at": "2027-03-01T09:00:00Z", "evidence_due_at": "2027-03-08T09:00:00Z",
		})
		if text, there := got.json["evidence"]; there {
			t.Errorf("a new dispute has \"evidence\": %q; want no such name until evidence is sent", text)
		}
	})
	t.Run("GET /disputes/{id} answers 200 with that dispute", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		call(d, "POST", "/disputes", strings.Replace(newDispute, "P-88", "P-89", 1))
		call(d, "GET", "/disputes/D-2", "").want(t, 200, map[string]any{"id": "D-2", "payment_id": "P-89", "status": "needs_evidence"})
	})
	t.Run("evidence in time answers 200, and the dispute keeps it", func(t *testing.T) {
		d := newDesk()
		due := d.due()
		call(d, "POST", "/disputes", newDispute)
		d.now = due.Add(-time.Nanosecond)
		sent := map[string]any{"id": "D-1", "status": "evidence_sent", "evidence": delivered}
		call(d, "POST", "/disputes/D-1/evidence", evidence).want(t, 200, sent)
		call(d, "GET", "/disputes/D-1", "").want(t, 200, sent)
	})
	t.Run("evidence at the due moment gets 409, because it is too late", func(t *testing.T) {
		d := newDesk()
		due := d.due()
		call(d, "POST", "/disputes", newDispute)
		d.now = due
		call(d, "POST", "/disputes/D-1/evidence", evidence).wantRefusal(t, 409, "too_late")
		call(d, "GET", "/disputes/D-1", "").want(t, 200, map[string]any{"status": "needs_evidence", "evidence": nil})
	})
	t.Run("a second evidence gets 409, and the first one stays", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		call(d, "POST", "/disputes/D-1/evidence", evidence)
		call(d, "POST", "/disputes/D-1/evidence", `{"text": "a clearer photo of the signature"}`).wantRefusal(t, 409, "already_sent")
		call(d, "GET", "/disputes/D-1", "").want(t, 200, map[string]any{"evidence": delivered})
	})
	t.Run("a body that can't be read gets 400", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		for _, body := range []string{
			``,
			`{"merchant_id": "M-4"`,
			`amount_cents=4250`,
			strings.Replace(newDispute, "4250", `"42.50"`, 1),
			strings.Replace(newDispute, "amount_cents", "amout_cents", 1),
		} {
			call(d, "POST", "/disputes", body).wantRefusal(t, 400, "bad_json")
		}
		call(d, "POST", "/disputes/D-1/evidence", `{"txet": "delivered 20 February"}`).wantRefusal(t, 400, "bad_json")
	})
	t.Run("a broken rule gets 422, and the answer names the fields", func(t *testing.T) {
		d := newDesk()
		for _, amount := range []string{"0", "-4250"} {
			call(d, "POST", "/disputes", strings.Replace(newDispute, "4250", amount, 1)).wantRefusal(t, 422, "validation_failed", "amount_cents")
		}
		call(d, "POST", "/disputes", `{"merchant_id": "M-4", "payment_id": "   ", "amount_cents": 4250, "currency": "USD"}`).
			wantRefusal(t, 422, "validation_failed", "payment_id", "reason")
		call(d, "POST", "/disputes", newDispute)
		call(d, "POST", "/disputes/D-1/evidence", `{"text": "   "}`).wantRefusal(t, 422, "validation_failed", "text")
	})
	t.Run("an id that no dispute has gets 404", func(t *testing.T) {
		d := newDesk()
		call(d, "GET", "/disputes/D-99", "").wantRefusal(t, 404, "not_found")
		call(d, "POST", "/disputes/D-99/evidence", evidence).wantRefusal(t, 404, "not_found")
	})
	t.Run("our own trouble gets 500, and its text stays inside", func(t *testing.T) {
		h := httpapi.New(disputes.NewService(brokenStore{}, time.Now), tokens(), slog.New(slog.DiscardHandler))
		got := call(h, "POST", "/disputes", newDispute)
		if got.status != 500 {
			t.Errorf("the store failed, and %v\nwant 500", got)
		}
		if strings.Contains(got.raw, "10.0.0.7") {
			t.Errorf("the store failed, and %v\nThe client can read the address of our database. Log the error and send a text of your own", got)
		}
	})
	t.Run("disputes and refusals are sent as application/json", func(t *testing.T) {
		d := newDesk()
		for _, got := range []answer{
			call(d, "POST", "/disputes", newDispute),
			call(d, "GET", "/disputes/D-1", ""),
			call(d, "GET", "/disputes/D-99", ""),
		} {
			kind, _, _ := mime.ParseMediaType(got.header.Get("Content-Type"))
			if kind != "application/json" {
				t.Errorf("%v\nand the Content-Type %q; want application/json", got, kind)
			}
		}
	})
}

// brokenStore fails the way a database can.
type brokenStore struct{ disputes.Store }

func (brokenStore) Add(context.Context, disputes.Dispute) (disputes.Dispute, error) {
	return disputes.Dispute{}, errors.New("dial tcp 10.0.0.7:5432: connection refused")
}
