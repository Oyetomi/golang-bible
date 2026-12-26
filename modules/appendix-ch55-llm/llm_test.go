package main

import (
	"context"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	anthropic "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

func d17() Example { return labelled()[0] }

func TestCheckFindsEachProblem(t *testing.T) {
	docs := d17().Docs
	good := d17().Truth[1]
	for _, tc := range []struct {
		rule string
		edit func(*Claim)
	}{
		{"", func(*Claim) {}},
		{"", func(c *Claim) { c.Quote = strings.ReplaceAll(c.Quote, " ", "\n ") }}, // spacing is forgiven
		{"unknown topic", func(c *Claim) { c.Topic = "won" }},
		{"empty statement", func(c *Claim) { c.Statement = " " }},
		{"link in statement", func(c *Claim) { c.Statement = "See https://files.example" }},
		{"unknown document", func(c *Claim) { c.DocID = "E-9" }},
		{"quote too short", func(c *Claim) { c.Quote = "6 May" }},
		{"quote not in document", func(c *Claim) { c.Quote = "signed for by the shopper" }},
		{"quote not in document", func(c *Claim) { c.DocID = "E-1" }},
		{"wrong kind of document", func(c *Claim) { c.DocID, c.Quote = "E-3", "I am still waiting for my order" }},
	} {
		c := good
		tc.edit(&c)
		got := ""
		if p := check(docs, []Claim{c}); len(p) > 0 {
			got = p[0].Rule
		}
		if got != tc.rule {
			t.Errorf("%+v: got %q, want %q", c, got, tc.rule)
		}
	}
}

func TestDecodeRefusesExtras(t *testing.T) {
	for _, text := range []string{`{"claims":[],"action":"close"}`, `{"claims":[]} and more`, `{"claims":[{"stat`, ``, `Sure!`} {
		if _, err := decode(text); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
	if _, err := decode(`{"claims":[]}`); err != nil {
		t.Error(err)
	}
}

func TestLabelsPassTheChecks(t *testing.T) {
	if n := len(labelled()); n != 40 {
		t.Fatalf("%d examples", n)
	}
	for i, e := range labelled() {
		if p := check(e.Docs, e.Truth); len(p) > 0 {
			t.Errorf("example %d: %+v", i, p)
		}
		if p := check(e.masked().Docs, e.Truth); len(p) > 0 {
			t.Errorf("example %d after masking: %+v", i, p)
		}
	}
}

func TestSchemaKeepsPropertyOrder(t *testing.T) {
	raw, err := request(anthropic.ModelClaudeOpus5_6, d17().Bundle, maxTokens).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	at := -1
	for _, name := range []string{`"statement":{"type"`, `"quote":{"type"`, `"doc_id":{"type"`, `"topic":{"type"`} {
		next := strings.Index(body, name)
		if next <= at {
			t.Fatalf("%s is out of order", name)
		}
		at = next
	}
}

// Whatever the model does, a bundle costs at most maxCalls calls and the
// reader gets the documents.
func TestEveryFailureIsBounded(t *testing.T) {
	good := answerJSON(d17().Truth)
	all := []Reply{
		{Text: good},
		{Text: answerJSON(spoil(d17(), Invented))},
		{Text: "no"},
		{Text: good, Stop: "max_tokens"},
		{Text: good, Stop: "schema_enforcement_failed"},
		{Stop: "refusal"},
		{Status: 400}, {Status: 401}, {Status: 429, RetryAfter: "2"}, {Status: 429, RetryAfter: "600"},
		{Status: 500}, {Status: 529},
	}
	var script []Reply
	n := 0
	in := NewStandIn(func(Call) Reply { n++; return script[(n-1)%len(script)] })
	defer in.Close()
	for i := range len(all) * len(all) * len(all) {
		script, n = []Reply{all[i%len(all)], all[i/len(all)%len(all)], all[i/len(all)/len(all)]}, 0
		s := NewService(in.URL, time.Now)
		s.Wait = func(context.Context, time.Duration) error { return nil }
		res := s.Summarise(context.Background(), d17().Bundle)
		if n > maxCalls || n != res.Calls {
			t.Fatalf("%v: %d calls reached the server, result says %d", script, n, res.Calls)
		}
		if len(res.Docs) != 3 {
			t.Fatalf("%v: the documents are gone", script)
		}
		if (res.Summary == nil) == (res.Why == "") {
			t.Fatalf("%v: summary %v, reason %q", script, res.Summary, res.Why)
		}
		if res.Summary != nil && len(check(d17().masked().Docs, res.Summary.Claims)) > 0 {
			t.Fatalf("%v: an unchecked summary got out", script)
		}
	}
}

func TestReaderLeaving(t *testing.T) {
	s, in := newService(func(Call) Reply { return Reply{Delay: time.Second} })
	defer in.Close()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)
	res := s.Summarise(ctx, d17().Bundle)
	if res.Calls != 1 || s.Breakers[s.Models[0]].failures != 0 {
		t.Errorf("calls %d, failures %d", res.Calls, s.Breakers[s.Models[0]].failures)
	}
}

func TestBreaker(t *testing.T) {
	clk := newClock()
	b := &Breaker{now: clk.now, trip: 2, rest: 30 * time.Second}
	b.Record(false)
	b.Record(false)
	if b.Allow() {
		t.Fatal("open breaker let a call through")
	}
	clk.add(31 * time.Second)
	if !b.Allow() || b.Allow() {
		t.Fatal("want exactly one test call")
	}
	b.Record(false)
	if b.Allow() {
		t.Fatal("a failed test should open it again")
	}
	clk.add(31 * time.Second)
	b.Allow()
	b.Record(true)
	if !b.Allow() || !b.Allow() {
		t.Fatal("a good test should close it")
	}
}

func TestBudgetUnderLoad(t *testing.T) {
	s, in := newService(right(labelled()))
	defer in.Close()
	s.Budget = NewBudget(200_000_000) // 20 cents
	var wg sync.WaitGroup
	for range 60 {
		wg.Go(func() { s.Summarise(context.Background(), d17().Bundle) })
	}
	wg.Wait()
	if used := s.Budget.used["M-4"]; used > 200_000_000 || used == 0 {
		t.Errorf("used %v of $0.20", used)
	}
}

func TestStandInCache(t *testing.T) {
	clk := newClock()
	in := NewStandIn(right(labelled()))
	defer in.Close()
	in.Now = clk.now
	client := anthropic.NewClient(option.WithBaseURL(in.URL), option.WithAPIKey("x"))
	read := func(edit func(*anthropic.MessageNewParams)) int64 {
		p := request(anthropic.ModelClaudeOpus5_6, d17().Bundle, maxTokens)
		p.System = slices.Clone(p.System)
		edit(&p)
		msg, err := client.Messages.New(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		return msg.Usage.CacheReadInputTokens
	}
	same := func(*anthropic.MessageNewParams) {}
	if read(same) != 0 {
		t.Error("the first request can't be a hit")
	}
	clk.add(4 * time.Minute)
	if read(same) == 0 {
		t.Error("want a hit after 4 minutes")
	}
	clk.add(4 * time.Minute)
	if read(same) == 0 {
		t.Error("use should have kept it alive")
	}
	if read(func(p *anthropic.MessageNewParams) { p.System[0].Text += " " }) != 0 {
		t.Error("one extra space should miss")
	}
	clk.add(6 * time.Minute)
	if read(same) != 0 {
		t.Error("want a miss after 6 quiet minutes")
	}
}

func TestStats(t *testing.T) {
	low, high := wilson(29, 40)
	if math.Abs(low-0.572) > 0.001 || math.Abs(high-0.839) > 0.001 {
		t.Errorf("wilson: %.4f %.4f", low, high)
	}
	if p := signTest(7, 2); math.Abs(p-92.0/512) > 1e-9 { // 2 * (1+9+36) / 2^9
		t.Errorf("sign test: %v", p)
	}
	if _, k := kappa(45, 0, 15, 0); k != 0 {
		t.Errorf("approving everything should score 0, got %v", k)
	}
	if _, k := kappa(30, 0, 0, 30); k != 1 {
		t.Errorf("perfect agreement should score 1, got %v", k)
	}
}

func TestMask(t *testing.T) {
	got := mask("card 4242-4242-4242-4242 mail a.b@example.com order 5521")
	if got != "card [card ending 4242] mail [email] order 5521" {
		t.Error(got)
	}
}
