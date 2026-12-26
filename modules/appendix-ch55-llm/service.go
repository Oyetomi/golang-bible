package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	anthropic "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Result is what the staff screen receives. Docs is always filled, so
// the page works when Summary is nil.
type Result struct {
	Docs    []Doc
	Summary *Summary
	Model   anthropic.Model // which model wrote the summary
	Why     string          // why there is no summary
	Calls   int
	Cost    Nano
	Failed  []Problem // checks that failed on the first answer
}

const (
	maxCalls  = 3    // for one bundle, whatever goes wrong
	maxTokens = 2000 // for one answer, including thinking
	maxWait   = 10 * time.Second
)

// Service reads bundles. Models are tried in order.
type Service struct {
	Client   anthropic.Client
	Models   []anthropic.Model
	Breakers map[anthropic.Model]*Breaker
	Retries  *RetryBudget
	Budget   *Budget
	Total    time.Duration // for one bundle, all calls and waits together
	Wait     func(context.Context, time.Duration) error
}

func NewService(baseURL string, now func() time.Time) *Service {
	models := []anthropic.Model{anthropic.ModelClaudeOpus5_6, anthropic.ModelClaudeSonnet5_6}
	s := &Service{
		Client: anthropic.NewClient(
			option.WithBaseURL(baseURL),
			option.WithAPIKey("no-key-needed-here"),
			option.WithMaxRetries(0), // retries are decided below, in one place
			option.WithRequestTimeout(30*time.Second),
		),
		Models:   models,
		Breakers: map[anthropic.Model]*Breaker{},
		Retries:  &RetryBudget{tenths: fullBudget},
		Budget:   NewBudget(1_000_000_000), // one dollar for each merchant each day
		Total:    60 * time.Second,
		Wait:     wait,
	}
	for _, m := range models {
		s.Breakers[m] = &Breaker{now: now, trip: 5, rest: 30 * time.Second}
	}
	return s
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Summarise makes at most maxCalls calls and always returns something a
// person can work with.
func (s *Service) Summarise(ctx context.Context, b Bundle) Result {
	ctx, cancel := context.WithTimeout(ctx, s.Total)
	defer cancel()
	s.Retries.Bundle()
	res := Result{Docs: b.Docs} // people see the documents as they arrived
	b = b.masked()              // the model sees them with card numbers hidden

models:
	for _, model := range s.Models {
		req := request(model, b, maxTokens)
		for second := false; res.Calls < maxCalls; second = true {
			msg, err := s.call(ctx, b.MerchantID, req, &res)
			res.Why = reason(msg, err)

			switch {
			case errors.Is(err, errResting):
				continue models
			case busy(err):
				after := retryAfter(err)
				if second || res.Calls == maxCalls || after > maxWait ||
					!s.Retries.Take() || s.Wait(ctx, after) != nil {
					continue models
				}
			case err != nil: // no budget, or a mistake of ours: a retry can't help
				return res
			case msg.StopReason == anthropic.StopReasonRefusal:
				continue models // the same model would probably refuse again
			case msg.StopReason != anthropic.StopReasonEndTurn: // cut off, or off the schema
				if second {
					return res
				}
				req.MaxTokens *= 2
			default:
				claims, problems := inspect(b.Docs, msg)
				if len(problems) == 0 {
					res.Summary = &Summary{Claims: claims, Missing: Missing(b.Reason, claims)}
					res.Model, res.Why = model, ""
					return res
				}
				if second {
					return res // one repair, not more
				}
				res.Failed = problems
				req = repair(req, msg, problems)
			}
		}
	}
	return res
}

var (
	errBudget  = errors.New("today's budget is used up")
	errResting = errors.New("the model is resting after failures")
)

// call asks the budget and the breaker, makes one request, and tells
// both what happened.
func (s *Service) call(ctx context.Context, merchant string, req anthropic.MessageNewParams, res *Result) (*anthropic.Message, error) {
	var spent Nano
	hold := worstCase(req)
	if !s.Budget.Hold(merchant, hold) {
		return nil, errBudget
	}
	defer func() { s.Budget.Settle(merchant, hold, spent) }()

	breaker := s.Breakers[req.Model]
	if !breaker.Allow() {
		return nil, errResting
	}
	res.Calls++
	msg, err := s.Client.Messages.New(ctx, req)
	if errors.Is(err, context.Canceled) {
		breaker.Skip() // the reader left: that says nothing about the model
		return nil, err
	}
	breaker.Record(!busy(err))
	if err == nil {
		spent = cost(req.Model, msg.Usage)
		res.Cost += spent
	}
	return msg, err
}

// worstCase counts every byte of the request as a token, which is about
// four times too many, and an answer that uses every token it is allowed.
func worstCase(req anthropic.MessageNewParams) Nano {
	body, err := req.MarshalJSON()
	if err != nil {
		return 1 << 62 // can't be priced, so it can't be sent
	}
	p := prices[req.Model]
	return Nano(len(body))*p.Write5m + Nano(req.MaxTokens)*p.Output
}

// inspect reads the claims and checks them.
func inspect(docs []Doc, msg *anthropic.Message) ([]Claim, []Problem) {
	claims, err := decode(answerText(msg))
	if err != nil {
		return nil, []Problem{{0, "not the agreed JSON", "the answer isn't JSON in the agreed shape"}}
	}
	return claims, check(docs, claims)
}

// busy reports whether the failure is the provider's, or the network's,
// and may pass.
func busy(err error) bool {
	if err == nil || errors.Is(err, errBudget) || errors.Is(err, errResting) || errors.Is(err, context.Canceled) {
		return false
	}
	var api *anthropic.Error
	if !errors.As(err, &api) {
		return true // no answer at all: a timeout or a broken connection
	}
	if api.ErrorCode() == anthropic.ErrorCodeEnforcedSpendLimitReached {
		return false // our own spending limit: waiting won't clear it
	}
	switch api.StatusCode {
	case http.StatusRequestTimeout, http.StatusConflict, http.StatusTooManyRequests:
		return true
	}
	return api.StatusCode >= 500
}

// retryAfter reads the wait the provider asked for, or returns 1 second.
func retryAfter(err error) time.Duration {
	var api *anthropic.Error
	if errors.As(err, &api) && api.Response != nil {
		if n, err := strconv.Atoi(api.Response.Header.Get("Retry-After")); err == nil && n >= 0 {
			return time.Duration(n) * time.Second
		}
	}
	return time.Second
}

// reason is a short text for logs and for the screen.
func reason(msg *anthropic.Message, err error) string {
	var api *anthropic.Error
	switch {
	case busy(err):
		return "the model is busy or too slow"
	case errors.As(err, &api):
		return "our request was wrong"
	case err != nil:
		return err.Error()
	case msg.StopReason == anthropic.StopReasonRefusal:
		return "the model refused"
	case msg.StopReason != anthropic.StopReasonEndTurn:
		return "the answer was cut off"
	}
	return "the answer failed our checks"
}
