// Package aiusage contains value-only accounting for observed text model
// calls. Its estimates are process statistics, not a provider invoice.
package aiusage

import (
	"math"
	"strings"
	"time"
)

type Source uint8

const (
	Other Source = iota
	Chat
	Title
	LiveEval
	SourceCount
)

type Role uint8

const (
	Answer Role = iota
	Structured
	RoleCount
)

// Source: https://help.aliyun.com/zh/model-studio/qwen3-8-flash
// Beijing standard online text, CNY * 1e-9 per token. Change the version
// when the price or the applicability of this table changes.
const (
	Basis      = "qwen3.8-flash-beijing-text-20261229"
	PriceDate  = "2026-12-29"
	Model      = "qwen3.8-flash"
	InputNano  = 800
	CachedNano = 100
	OutputNano = 2700
	MaxTokens  = 100_000_000
)

type Rates [RoleCount]bool

func Pricing(base, answer, structured string) Rates {
	if strings.TrimSuffix(base, "/") != "https://dashscope.aliyuncs.com/compatible-mode/v1" {
		return Rates{}
	}
	if structured == "" {
		structured = answer
	}
	return Rates{answer == Model, structured == Model}
}

type Tokens struct {
	Input     uint64 `json:"p"`
	Output    uint64 `json:"o"`
	Cached    uint64 `json:"c"`
	Reasoning uint64 `json:"r,omitempty"`
}

func Validate(prompt, completion, total, cached, reasoning int) (Tokens, bool) {
	if prompt <= 0 || prompt > MaxTokens || completion < 0 || completion > MaxTokens ||
		total != prompt+completion || total > MaxTokens || cached < 0 || cached > prompt || reasoning < 0 || reasoning > completion {
		return Tokens{}, false
	}
	return Tokens{uint64(prompt), uint64(completion), uint64(cached), uint64(reasoning)}, true
}

func (t *Tokens) add(x Tokens) bool {
	if math.MaxUint64-t.Input < x.Input || math.MaxUint64-t.Output < x.Output ||
		math.MaxUint64-t.Cached < x.Cached || math.MaxUint64-t.Reasoning < x.Reasoning {
		return false
	}
	t.Input += x.Input
	t.Output += x.Output
	t.Cached += x.Cached
	t.Reasoning += x.Reasoning
	return true
}

// Estimate retains the exact subset behind the amount, including when
// other successful calls lack an applicable price or usage.
type Estimate struct {
	Samples  uint64
	Tokens   Tokens
	Nano     uint64
	Overflow bool
}

func (e *Estimate) Add(t Tokens) {
	if t.Cached > t.Input || e.Samples == math.MaxUint64 {
		e.Overflow = true
		return
	}
	// Sample coverage remains exact even if the monetary sum is unavailable.
	e.Samples++
	if e.Overflow {
		return
	}
	n := e.Nano
	for _, item := range [...]struct{ count, rate uint64 }{{t.Input - t.Cached, InputNano}, {t.Cached, CachedNano}, {t.Output, OutputNano}} {
		if item.count > (math.MaxUint64-n)/item.rate {
			e.Overflow = true
			return
		}
		n += item.count * item.rate
	}
	if !e.Tokens.add(t) {
		e.Overflow = true
		return
	}
	e.Nano = n
}

type Call struct {
	Tokens                 Tokens
	Valid, Success, Priced bool
}

type Summary struct {
	Attempts, Finished, Failed        uint64
	Valid, MissingPrice, MissingUsage uint64
	Tokens                            Tokens
	Priced                            Estimate
	Overflow                          bool
}

func (s *Summary) Begin() {
	if s.Attempts == math.MaxUint64 {
		s.Overflow = true
		return
	}
	s.Attempts++
}
func (s *Summary) Finish(call Call) {
	if s.Finished >= s.Attempts {
		s.Overflow = true
		return
	}
	s.Finished++
	if call.Valid {
		s.Valid++
		if !s.Tokens.add(call.Tokens) || s.Tokens.Input > math.MaxUint64-s.Tokens.Output {
			s.Overflow = true
		}
	}
	switch {
	case !call.Success:
		s.Failed++
	case !call.Valid:
		s.MissingUsage++
	case !call.Priced:
		s.MissingPrice++
	default:
		s.Priced.Add(call.Tokens)
	}
}

type AdmissionGroup struct {
	Allowed, Minute, Day, Concurrency, Capacity, Unavailable uint64
}
type Admission struct {
	Enabled             bool
	Chat, Title, Search AdmissionGroup
}
type Snapshot struct {
	Since        time.Time
	Rates        Rates
	Total        Summary
	Sources      [SourceCount]Summary
	Roles        [SourceCount][RoleCount]Summary
	ReplySavings Estimate
	UnpricedHits uint64
	Admission    Admission
}
