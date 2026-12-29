package aiusage

import (
	"math"
	"sync"
)

// Original is optional V1 reply metadata. Store counts, never prices,
// per-user information or provider-specific messages. A hit revalidates
// these values against the current role configuration.
type Original struct {
	Version      uint8     `json:"v"`
	PriceVersion uint32    `json:"price"`
	Answer       RoleUsage `json:"answer"`
	Structured   RoleUsage `json:"structured"`
}

const priceVersion = 20261229

type RoleUsage struct {
	Calls uint16 `json:"n"`
	Tokens
}

func (r RoleUsage) valid(priced bool) bool {
	if r.Calls == 0 {
		return r.Tokens == (Tokens{})
	}
	maximum := uint64(r.Calls) * MaxTokens
	return priced && r.Input >= uint64(r.Calls) && r.Input <= maximum && r.Output <= maximum-r.Input &&
		r.Cached <= r.Input && r.Reasoning == 0
}

func (o Original) PricedTokens(prices Rates) (Tokens, bool) {
	if o.Version != 1 || o.PriceVersion != priceVersion || o.Answer.Calls == 0 ||
		!o.Answer.valid(prices[Answer]) || !o.Structured.valid(prices[Structured]) {
		return Tokens{}, false
	}
	t := o.Answer.Tokens
	ok := t.add(o.Structured.Tokens)
	return t, ok
}

// Collector is owned by a single eligible cache miss. No request or model
// object is retained. Terminal state is independent from price coverage.
type Collector struct {
	mu                   sync.Mutex
	roles                [RoleCount]RoleUsage
	pending              int
	pendingAnswerStreams int
	streamFailed         bool
	incomplete           bool
}

func (c *Collector) Begin(role Role, stream bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending++
	if role == Answer && stream {
		c.pendingAnswerStreams++
	}
}
func (c *Collector) Finish(role Role, stream bool, call Call) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending--
	if role == Answer && stream {
		c.pendingAnswerStreams--
		if !call.Success {
			c.streamFailed = true
		}
	}
	value := &c.roles[role]
	if !call.Success || !call.Priced || !call.Valid || value.Calls == math.MaxUint16 {
		c.incomplete = true
		return
	}
	call.Tokens.Reasoning = 0 // already included in output
	value.Calls++
	if !value.Tokens.add(call.Tokens) {
		c.incomplete = true
	}
}

// ForCache returns optional metadata and whether the body is safe to write.
func (c *Collector) ForCache() (*Original, bool) {
	if c == nil {
		return nil, true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.streamFailed || c.pendingAnswerStreams != 0 {
		return nil, false
	}
	if c.incomplete || c.pending != 0 || c.roles[Answer].Calls == 0 {
		return nil, true
	}
	return &Original{Version: 1, PriceVersion: priceVersion, Answer: c.roles[Answer], Structured: c.roles[Structured]}, true
}
