package main

import (
	"fmt"
	"sync"

	anthropic "github.com/anthropics/anthropic-sdk-go/v2"
)

// Nano is money in billionths of a US dollar. Prices are published in
// dollars for a million tokens, and $4 for a million tokens is exactly
// 4,000 billionths for one token, so every sum here is a whole number.
type Nano int64

func (n Nano) String() string { return fmt.Sprintf("$%.6f", float64(n)/1e9) }

// Price is what one token costs, by the way it was used.
type Price struct{ Input, Write5m, Write1h, Read, Output Nano }

// prices were read from the provider's pricing page on 23 December 2026.
// They will change. Read the page, then edit this table.
var prices = map[anthropic.Model]Price{
	anthropic.ModelClaudeOpus5_6:   {Input: 4000, Write5m: 5000, Write1h: 8000, Read: 200, Output: 20000},
	anthropic.ModelClaudeSonnet5_6: {Input: 2000, Write5m: 2500, Write1h: 4000, Read: 100, Output: 10000},
}

// cost turns the usage fields of one answer into money.
func cost(model anthropic.Model, u anthropic.Usage) Nano {
	p := prices[model]
	return Nano(u.InputTokens)*p.Input +
		Nano(u.CacheCreation.Ephemeral1hInputTokens)*p.Write1h +
		Nano(u.CacheCreationInputTokens-u.CacheCreation.Ephemeral1hInputTokens)*p.Write5m +
		Nano(u.CacheReadInputTokens)*p.Read +
		Nano(u.OutputTokens)*p.Output
}

// Budget limits what each merchant's bundles may cost in one day. It
// works like a card payment: hold the worst case first, then settle for
// the real amount.
type Budget struct {
	mu    sync.Mutex
	limit Nano
	used  map[string]Nano // merchant -> held + settled today
}

func NewBudget(limit Nano) *Budget { return &Budget{limit: limit, used: map[string]Nano{}} }

// Hold sets the amount aside, or says no.
func (b *Budget) Hold(merchant string, amount Nano) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.used[merchant]+amount > b.limit {
		return false
	}
	b.used[merchant] += amount
	return true
}

// Settle replaces a hold with what the call really cost.
func (b *Budget) Settle(merchant string, held, real Nano) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.used[merchant] += real - held
}
