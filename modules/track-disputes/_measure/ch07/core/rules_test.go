// Package core asks two designs of the same screen to keep the same rules:
//
//	go test ./core -version form
//	go test ./core -version actions
package core

import (
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"measure/core/actions"
	"measure/core/form"
)

var version = flag.String("version", "actions", "form or actions")

// A desk is what Ana and Ben sit at. Each test gets a new one, with dispute D-17.
type desk struct {
	t   *testing.T
	now time.Time
	url string
}

var opened = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

func newDesk(t *testing.T) *desk {
	d := &desk{t: t, now: opened}
	clock := func() time.Time { return d.now }
	start := form.Dispute{
		ID: "D-17", MerchantID: "M-4", AmountCents: 4250,
		Status: "needs_evidence", EvidenceDueAt: opened.Add(7 * 24 * time.Hour),
	}
	h := form.New(start, clock)
	if *version == "actions" {
		h = actions.New(actions.Dispute(start), clock)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	d.url = srv.URL + "/disputes/D-17"
	return d
}

// day moves the clock to that many days after the dispute was opened.
func (d *desk) day(n int) { d.now = opened.AddDate(0, 0, n) }

func (d *desk) call(method, path string, body any) form.Dispute {
	d.t.Helper()
	text, err := json.Marshal(body)
	if err != nil {
		d.t.Fatal(err)
	}
	req, err := http.NewRequest(method, d.url+path, strings.NewReader(string(text)))
	if err != nil {
		d.t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		d.t.Fatal(err)
	}
	defer res.Body.Close()
	var got form.Dispute
	_ = json.NewDecoder(res.Body).Decode(&got) // a refusal leaves it empty
	return got
}

// open returns the dispute as the screen shows it now.
func (d *desk) open() form.Dispute { return d.call("GET", "", nil) }

// save sends a whole form. The actions version has no such call.
func (d *desk) save(f form.Dispute) { d.call("PUT", "", f) }

// send sends evidence the way each version means it to be sent.
func (d *desk) send(text string) {
	if *version == "actions" {
		d.call("POST", "/evidence", map[string]string{"text": text})
		return
	}
	f := d.open()
	f.Evidence, f.Status = text, "evidence_sent"
	d.save(f)
}

// note saves a note, starting from the screen as it was when somebody opened it.
func (d *desk) note(screen form.Dispute, text string) {
	if *version == "actions" {
		d.call("PUT", "/note", map[string]string{"note": text})
		return
	}
	screen.Note = text
	d.save(screen)
}

func TestRules(t *testing.T) {
	for _, tc := range []struct {
		rule string
		do   func(d *desk)
		ok   func(got form.Dispute) bool
	}{
		{"evidence on day 4 counts",
			func(d *desk) { d.day(4); d.send("courier record") },
			func(got form.Dispute) bool {
				return got.Evidence == "courier record" && got.Status == "evidence_sent"
			}},
		{"evidence on day 9 is refused",
			func(d *desk) { d.day(9); d.send("courier record") },
			func(got form.Dispute) bool { return got.Evidence == "" }},
		{"moving the due date doesn't let late evidence in",
			func(d *desk) {
				d.day(9)
				f := d.open()
				f.EvidenceDueAt = f.EvidenceDueAt.AddDate(0, 0, 5)
				d.save(f)
				d.send("courier record")
			},
			func(got form.Dispute) bool { return got.Evidence == "" }},
		{"a second text doesn't replace the first",
			func(d *desk) { d.day(4); d.send("courier record"); d.send("a photo") },
			func(got form.Dispute) bool { return got.Evidence == "courier record" }},
		{"a dispute with evidence says so",
			func(d *desk) {
				f := d.open()
				f.Evidence = "courier record" // and nobody touches the status
				d.save(f)
			},
			func(got form.Dispute) bool { return got.Evidence == "" || got.Status == "evidence_sent" }},
		{"a status that doesn't exist is refused",
			func(d *desk) {
				f := d.open()
				f.Status = "evidence_snet"
				d.save(f)
			},
			func(got form.Dispute) bool { return got.Status != "evidence_snet" }},
		{"nobody wins a dispute by typing it",
			func(d *desk) {
				f := d.open()
				f.Status = "won"
				d.save(f)
			},
			func(got form.Dispute) bool { return got.Status != "won" }},
		{"the disputed amount stays what the network said",
			func(d *desk) {
				f := d.open()
				f.AmountCents = 425
				d.save(f)
			},
			func(got form.Dispute) bool { return got.AmountCents == 4250 }},
		{"saving a note doesn't wipe out evidence",
			func(d *desk) {
				screen := d.open()       // Ana opens the dispute at nine
				d.send("courier record") // Ben sends the evidence
				d.note(screen, "Acme rang, all fine")
			},
			func(got form.Dispute) bool {
				return got.Evidence == "courier record" && got.Note == "Acme rang, all fine"
			}},
	} {
		t.Run(tc.rule, func(t *testing.T) {
			d := newDesk(t)
			tc.do(d)
			if got := d.open(); !tc.ok(got) {
				t.Errorf("broken: status %q, evidence %q, %d cents, due %s",
					got.Status, got.Evidence, got.AmountCents, got.EvidenceDueAt.Format("2 January"))
			}
		})
	}
}
