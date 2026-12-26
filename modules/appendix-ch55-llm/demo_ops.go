package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	anthropic "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// clock is a hand-driven clock, so that a day takes a moment.
type clock struct{ t time.Time }

func newClock() *clock               { return &clock{time.Date(2026, 5, 11, 9, 0, 0, 0, time.UTC)} }
func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func right(examples []Example) func(Call) Reply {
	return scriptFor(examples, "no faults planted")
}

// demoUsage reads two bundles, one after the other, and prints the usage
// fields of each answer.
func demoUsage() error {
	examples := labelled()
	in := NewStandIn(right(examples))
	defer in.Close()
	client := anthropic.NewClient(option.WithBaseURL(in.URL), option.WithAPIKey("no-key-needed-here"))
	fmt.Printf("%-8s %12s %28s %24s %13s %10s\n", "dispute", "input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens", "output_tokens", "cost")
	for _, i := range []int{0, 8} {
		msg, err := client.Messages.New(context.Background(), request(anthropic.ModelClaudeOpus5_6, examples[i].Bundle, maxTokens))
		if err != nil {
			return err
		}
		u := msg.Usage
		fmt.Printf("%-8s %12d %28d %24d %13d %10v\n", examples[i].DisputeID, u.InputTokens, u.CacheCreationInputTokens, u.CacheReadInputTokens, u.OutputTokens, cost(anthropic.ModelClaudeOpus5_6, u))
	}
	return nil
}

// demoCache sends one day of bundles in several ways and adds up the
// usage fields.
func demoCache() error {
	examples := labelled()
	noMark := func(p *anthropic.MessageNewParams, _ time.Time) {
		p.System[0].CacheControl = anthropic.CacheControlEphemeralParam{}
	}
	stable := func(*anthropic.MessageNewParams, time.Time) {}
	stamp := func(p *anthropic.MessageNewParams, now time.Time) {
		p.System[0].Text = "Now: " + now.Format(time.RFC3339) + "\n\n" + p.System[0].Text
	}
	late := func(p *anthropic.MessageNewParams, now time.Time) {
		noMark(p, now)
		p.Messages[2].OfUser.Content[1].OfText.CacheControl = anthropic.NewCacheControlEphemeralParam()
	}
	hour := func(p *anthropic.MessageNewParams, _ time.Time) {
		p.System[0].CacheControl.TTL = anthropic.CacheControlEphemeralTTLTTL1h
	}
	days := []struct {
		name    string
		bundles int
		every   time.Duration
		ways    []struct {
			name string
			edit func(*anthropic.MessageNewParams, time.Time)
		}
	}{
		{"busy day: 300 bundles, one every 96 seconds", 300, 96 * time.Second, []struct {
			name string
			edit func(*anthropic.MessageNewParams, time.Time)
		}{
			{"no cache mark", noMark},
			{"mark after the stable part", stable},
			{"the time of day at the top", stamp},
			{"mark after the evidence", late},
		}},
		{"quiet day: 24 bundles, one every 20 minutes", 24, 20 * time.Minute, []struct {
			name string
			edit func(*anthropic.MessageNewParams, time.Time)
		}{
			{"no cache mark", noMark},
			{"mark after the stable part, 5 minutes", stable},
			{"mark after the stable part, 1 hour", hour},
		}},
	}
	for _, day := range days {
		fmt.Printf("%s\n%-39s %9s %9s %9s %9s %9s\n", day.name, "", "input", "written", "read", "output", "cost")
		for _, way := range day.ways {
			clk := newClock()
			in := NewStandIn(right(examples))
			in.Now = clk.now
			client := anthropic.NewClient(option.WithBaseURL(in.URL), option.WithAPIKey("no-key-needed-here"))
			var input, written, read, output int64
			var total Nano
			for i := range day.bundles {
				p := request(anthropic.ModelClaudeOpus5_6, examples[i%len(examples)].Bundle, maxTokens)
				p.System = append([]anthropic.TextBlockParam(nil), p.System...)
				way.edit(&p, clk.now())
				msg, err := client.Messages.New(context.Background(), p)
				if err != nil {
					in.Close()
					return err
				}
				u := msg.Usage
				input, written = input+u.InputTokens, written+u.CacheCreationInputTokens
				read, output = read+u.CacheReadInputTokens, output+u.OutputTokens
				total += cost(p.Model, u)
				clk.add(day.every)
			}
			in.Close()
			fmt.Printf("%-39s %9d %9d %9d %9d %9s\n", way.name, input, written, read, output, fmt.Sprintf("$%.3f", float64(total)/1e9))
		}
		fmt.Println()
	}
	return nil
}

// demoBudget lets one merchant's broken upload script send the same
// bundle 500 times, with another merchant working normally.
func demoBudget() error {
	examples := labelled()
	in := NewStandIn(right(examples))
	defer in.Close()
	s := NewService(in.URL, in.Now)
	count := map[string]map[bool]int{"M-4": {}, "M-9": {}}
	why := ""
	for i := range 500 {
		res := s.Summarise(context.Background(), examples[0].Bundle)
		count["M-4"][res.Summary != nil]++
		if res.Summary == nil {
			why = res.Why
		}
		if i%50 == 0 {
			res := s.Summarise(context.Background(), examples[8].Bundle)
			count["M-9"][res.Summary != nil]++
		}
	}
	hold := worstCase(request(s.Models[0], examples[0].Bundle, maxTokens))
	fmt.Printf("limit for one merchant in one day: %v   worst case held for one call: %v\n", s.Budget.limit, hold)
	for _, m := range []string{"M-4", "M-9"} {
		fmt.Printf("%-4s  bundles %3d   summaries %3d   documents only %3d   spent %v\n", m, count[m][true]+count[m][false], count[m][true], count[m][false], s.Budget.used[m])
	}
	fmt.Printf("the reason given to M-4's bundles: %q\n", why)
	return nil
}

// demoFail walks through one failure at a time.
func demoFail() error {
	d17 := labelled()[0]
	good, bad := Reply{Text: answerJSON(d17.Truth)}, Reply{Text: answerJSON(spoil(d17, Invented))}
	opus, sonnet := string(anthropic.ModelClaudeOpus5_6), string(anthropic.ModelClaudeSonnet5_6)
	steps := func(first, second []Reply) func(Call) Reply {
		n := map[string]int{}
		return func(c Call) Reply {
			list := map[string][]Reply{opus: first, sonnet: second}[c.Model]
			r := list[min(n[c.Model], len(list)-1)]
			n[c.Model]++
			return r
		}
	}
	limited := Reply{Status: 429, ErrType: "rate_limit_error", RetryAfter: "7"}
	overloaded := Reply{Status: 529, ErrType: "overloaded_error"}
	rows := []struct {
		name          string
		first, second []Reply
	}{
		{"nothing goes wrong", []Reply{good}, []Reply{good}},
		{"invented quote, then a good repair", []Reply{bad, good}, []Reply{good}},
		{"invented quote twice", []Reply{bad}, []Reply{good}},
		{"not JSON at all, then good", []Reply{{Text: "Sure! Here is the list: {"}, good}, []Reply{good}},
		{"cut off, then good with more room", []Reply{{Text: `{"claims":[{"stat`, Stop: "max_tokens"}, good}, []Reply{good}},
		{"refusal", []Reply{{Stop: "refusal", Category: "cyber"}}, []Reply{good}},
		{"429, wait 7 seconds, then good", []Reply{limited, good}, []Reply{good}},
		{"529 twice", []Reply{overloaded}, []Reply{good}},
		{"too slow twice", []Reply{{Text: good.Text, Delay: 300 * time.Millisecond}}, []Reply{good}},
		{"400, our mistake", []Reply{{Status: 400, ErrType: "invalid_request_error"}}, []Reply{good}},
		{"both models overloaded", []Reply{overloaded}, []Reply{overloaded}},
	}
	fmt.Printf("%-34s %5s %6s %6s  %s\n", "what the script does", "first", "second", "waited", "what the reader gets")
	for _, r := range rows {
		s, in := newService(steps(r.first, r.second))
		s.Client = anthropic.NewClient(option.WithBaseURL(in.URL), option.WithAPIKey("no-key-needed-here"),
			option.WithMaxRetries(0), option.WithRequestTimeout(100*time.Millisecond))
		var waited time.Duration
		s.Wait = func(_ context.Context, d time.Duration) error { waited += d; return nil }
		res := s.Summarise(context.Background(), d17.Bundle)
		got := "documents: " + res.Why
		if res.Summary != nil {
			got = "summary from " + string(res.Model)
		}
		fmt.Printf("%-34s %5d %6d %6v  %s\n", r.name, in.Calls(opus), in.Calls(sonnet), waited, got)
		in.Close()
	}
	return nil
}

// demoOutage runs 200 bundles, two seconds apart. The first model is
// overloaded for bundles 61 to 140.
func demoOutage() error {
	examples := labelled()
	answer := right(examples)
	opus, sonnet := string(anthropic.ModelClaudeOpus5_6), string(anthropic.ModelClaudeSonnet5_6)
	bundle, wasted := 0, 0
	down := func(both bool) func(Call) Reply {
		return func(c Call) Reply {
			if bundle > 60 && bundle <= 140 && (c.Model == opus || both) {
				if c.Model == opus {
					wasted++
				}
				return Reply{Status: 529, ErrType: "overloaded_error", RetryAfter: "0"}
			}
			return answer(c)
		}
	}
	fmt.Println("200 bundles; the first model answers 529 for bundles 61 to 140")
	fmt.Printf("%-29s %14s %8s %15s %11s %16s\n", "", "calls to first", "refused", "calls to second", "summaries", "documents only")

	report := func(name string, both bool, run func(*StandIn, *clock) (int, error)) error {
		in := NewStandIn(down(both))
		defer in.Close()
		clk := newClock()
		wasted = 0
		summaries, err := run(in, clk)
		if err != nil {
			return err
		}
		fmt.Printf("%-29s %14d %8d %15d %11d %16d\n", name, in.Calls(opus), wasted, in.Calls(sonnet), summaries, 200-summaries)
		return nil
	}
	plain := func(in *StandIn, _ *clock) (int, error) {
		client := anthropic.NewClient(option.WithBaseURL(in.URL), option.WithAPIKey("no-key-needed-here"))
		ok := 0
		for bundle = 1; bundle <= 200; bundle++ {
			b := examples[bundle%len(examples)].Bundle
			msg, err := client.Messages.New(context.Background(), request(anthropic.ModelClaudeOpus5_6, b, maxTokens))
			if err != nil {
				continue
			}
			if _, problems := inspect(b.Docs, msg); len(problems) == 0 {
				ok++
			}
		}
		return ok, nil
	}
	ours := func(in *StandIn, clk *clock) (int, error) {
		s := NewService(in.URL, clk.now)
		s.Wait = func(context.Context, time.Duration) error { return nil }
		ok := 0
		for bundle = 1; bundle <= 200; bundle++ {
			if s.Summarise(context.Background(), examples[bundle%len(examples)].Bundle).Summary != nil {
				ok++
			}
			clk.add(2 * time.Second)
		}
		return ok, nil
	}
	if err := report("SDK defaults, one model", false, plain); err != nil {
		return err
	}
	if err := report("our service", false, ours); err != nil {
		return err
	}
	if err := report("our service, both models down", true, ours); err != nil {
		return err
	}
	return nil
}

// demoStream reads one answer as a stream, and one that breaks halfway.
func demoStream() error {
	d17 := labelled()[0]
	for _, broken := range []bool{false, true} {
		in := NewStandIn(func(Call) Reply { return Reply{Text: answerJSON(d17.Truth), Break: broken} })
		client := anthropic.NewClient(option.WithBaseURL(in.URL), option.WithAPIKey("no-key-needed-here"))
		msg, pieces, err := readStream(context.Background(), client, request(anthropic.ModelClaudeOpus5_6, d17.Bundle, maxTokens))
		in.Close()
		if err == nil {
			_, problems := inspect(d17.Docs, msg)
			fmt.Printf("%d pieces, stop reason %q, %d failed checks\n", pieces, msg.StopReason, len(problems))
			continue
		}
		var api *anthropic.Error
		fmt.Printf("%d pieces, then an error (an API error: %v)\n", pieces, errors.As(err, &api))
		text := msg.Content[0].Text // the unfinished block
		fmt.Printf("what we hold ends with: ...%s\n", text[max(0, len(text)-46):])
	}
	return nil
}

// readStream collects a streamed answer into one message.
func readStream(ctx context.Context, client anthropic.Client, p anthropic.MessageNewParams) (*anthropic.Message, int, error) {
	stream := client.Messages.NewStreaming(ctx, p)
	defer stream.Close()
	msg, pieces := &anthropic.Message{}, 0
	for stream.Next() {
		event := stream.Current()
		if err := msg.Accumulate(event); err != nil {
			return msg, pieces, err
		}
		if event.Type == "content_block_delta" {
			pieces++
		}
	}
	return msg, pieces, stream.Err()
}

// demoDrift runs 14 days of 300 bundles. From day 8 the script makes
// more mistakes, as a changed model or a changed kind of evidence might.
func demoDrift() error {
	examples := labelled()
	bad := 0.04
	rng := rand.New(rand.NewPCG(55, 17)) // fixed seed: the same days every time
	spoilNow := false
	answers, spoiled := map[string]string{}, map[string]string{}
	for _, e := range examples {
		answers[e.DisputeID] = answerJSON(e.Truth)
		if len(e.Truth) > 0 {
			spoiled[e.DisputeID] = answerJSON(spoil(e, UnknownDoc))
		}
	}
	in := NewStandIn(func(c Call) Reply {
		if text, ok := spoiled[c.Subject]; ok && spoilNow && !c.Repair {
			return Reply{Text: text}
		}
		return Reply{Text: answers[c.Subject]}
	})
	defer in.Close()
	clk := newClock()

	const week, perDay = 7, 300
	var first []int
	baseline := 0.0
	fmt.Println("day  first answers that failed a check   lowest likely rate   alarm")
	for day := 1; day <= 14; day++ {
		if day == 8 {
			bad = 0.10
		}
		s := NewService(in.URL, clk.now) // a new day: new budgets
		s.Budget = NewBudget(1 << 60)
		failed := 0
		for i := range perDay {
			spoilNow = rng.Float64() < bad
			e := examples[i%len(examples)]
			if len(e.Truth) == 0 {
				e = examples[0]
			}
			if res := s.Summarise(context.Background(), e.Bundle); len(res.Failed) > 0 {
				failed++
			}
		}
		clk.add(24 * time.Hour)
		low, _ := wilson(failed, perDay)
		alarm := ""
		if day <= week {
			first = append(first, failed)
			sum := 0
			for _, f := range first {
				sum += f
			}
			baseline = float64(sum) / float64(len(first)*perDay)
			alarm = "learning"
		} else if low > baseline {
			alarm = "ALARM"
		}
		fmt.Printf("%3d  %3d of %d  %4.1f%%  %-14s %5.1f%%  %14s\n", day, failed, perDay, 100*float64(failed)/perDay, strings.Repeat("#", failed/3), 100*low, alarm)
	}
	fmt.Printf("\nnormal rate learned in week one: %.1f%%\n", 100*baseline)
	return nil
}

func demoMask() error {
	for _, s := range []string{
		"Paid with 4242 4242 4242 4242, receipt to r.moss@example.com",
		"Tracking 003404341611234567, call 0555 0100",
		"My card is four two four two, and so on",
	} {
		fmt.Printf("%s\n  %s\n", s, mask(s))
	}
	return nil
}
