package fakenet

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"time"
)

// ServeHTTP answers one request, after whatever trouble is next in line.
func (n *Network) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	trouble := Slow(0)
	if len(n.troubles) > 0 {
		trouble, n.troubles = n.troubles[0], n.troubles[1:]
	}
	n.mu.Unlock()
	trouble(w, r, n.answer)
}

func (n *Network) answer(w http.ResponseWriter, r *http.Request) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /notices", n.notices)
	mux.HandleFunc("POST /notices/{id}/ack", n.ack)
	mux.HandleFunc("POST /cases/{ref}/rebuttals", n.rebut)
	mux.ServeHTTP(w, r)
}

func (n *Network) notices(w http.ResponseWriter, _ *http.Request) {
	n.mu.Lock()
	defer n.mu.Unlock()
	texts := []jsontext.Value{}
	for _, l := range n.mailbox {
		texts = append(texts, l.text)
	}
	say(w, http.StatusOK, map[string]any{"notices": texts})
}

func (n *Network) ack(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.mailbox = slices.DeleteFunc(n.mailbox, func(l letter) bool { return l.id == r.PathValue("id") })
	say(w, http.StatusOK, map[string]any{})
}

func (n *Network) rebut(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	defer n.mu.Unlock()
	key := r.Header.Get("Idempotency-Key")
	if key != "" {
		if first, ok := n.receipts[key]; ok {
			say(w, http.StatusOK, first)
			return
		}
	}
	var in struct {
		Stage string `json:"stage"`
		Stmt  string `json:"stmt"`
	}
	if err := json.UnmarshalRead(r.Body, &in); err != nil || in.Stmt == "" {
		refuse(w, http.StatusBadRequest, "BAD_REQ", "stage and stmt, please")
		return
	}
	round := r.PathValue("ref") + "/" + in.Stage
	c, ok := n.open[round]
	if !ok {
		refuse(w, http.StatusConflict, "NOT_OPEN", "no chargeback is waiting for an answer")
		return
	}
	lastDay, err := time.ParseInLocation("060102", c.RspBy, office)
	if err != nil {
		panic(err) // the test wrote a date that isn't one
	}
	now := n.now()
	if !now.Before(lastDay.AddDate(0, 0, 1)) {
		refuse(w, http.StatusConflict, "RSP_LATE", "response date "+c.RspBy+" has passed")
		return
	}
	delete(n.open, round)
	n.evidence[c.Ref] = append(n.evidence[c.Ref], in.Stmt)
	n.last++
	got := receipt{Rslt: "ACCEPTED", Rcpt: fmt.Sprintf("R-%d", n.last), Rcvd: now.In(office).Format(clock)}
	if key != "" {
		n.receipts[key] = got
	}
	n.tell(notice{St: "REBUTTED", Case: Case{Ref: c.Ref, Stage: c.Stage}})
	say(w, http.StatusOK, got)
}

func say(w http.ResponseWriter, status int, what any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.MarshalWrite(w, what)
}

func refuse(w http.ResponseWriter, status int, code, msg string) {
	say(w, status, map[string]string{"err": code, "msg": msg})
}

// A Trouble is something that goes wrong with one request. It may do the work or
// leave it.
type Trouble func(w http.ResponseWriter, r *http.Request, work http.HandlerFunc)

// Next puts troubles in line. Each request takes one, and when none is left, the
// network is well again.
func (n *Network) Next(troubles ...Trouble) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.troubles = append(n.troubles, troubles...)
}

// Slow waits before it does the work.
func Slow(d time.Duration) Trouble {
	return func(w http.ResponseWriter, r *http.Request, work http.HandlerFunc) {
		select {
		case <-time.After(d):
			work(w, r)
		case <-r.Context().Done(): // nobody is waiting any more
		}
	}
}

// Fail answers with a status and one of the network's own codes, and does nothing.
func Fail(status int, code string) Trouble {
	return func(w http.ResponseWriter, _ *http.Request, _ http.HandlerFunc) {
		refuse(w, status, code, http.StatusText(status))
	}
}

// LoseAnswer does the work. Then the line breaks, and the answer never arrives.
func LoseAnswer() Trouble {
	return func(_ http.ResponseWriter, r *http.Request, work http.HandlerFunc) {
		work(httptest.NewRecorder(), r)
		panic(http.ErrAbortHandler) // the way to close a connection without a word
	}
}

// Say answers 200 with a text of your choice, and does nothing.
func Say(text string) Trouble {
	return func(w http.ResponseWriter, _ *http.Request, _ http.HandlerFunc) { fmt.Fprint(w, text) }
}

// Flood answers 200 with a proper answer that is size bytes too long.
func Flood(size int) Trouble {
	return Say(`{"notices":[],"pad":"` + strings.Repeat("x", size) + `"}`)
}
