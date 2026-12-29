package presenter

import (
	"strconv"
	"time"

	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
)

type AIUsageDTO struct {
	Since        string                     `json:"since"`
	PriceBasis   PriceBasisDTO              `json:"priceBasis"`
	Total        UsageSummaryDTO            `json:"total"`
	Sources      map[string]UsageSummaryDTO `json:"sources"`
	ReplySavings ReplySavingsDTO            `json:"replySavings"`
	Admission    AdmissionDTO               `json:"admission"`
}

type PriceBasisDTO struct {
	Version             string `json:"version"`
	AsOf                string `json:"asOf"`
	Model               string `json:"model"`
	Region              string `json:"region"`
	InputNanoCny        int    `json:"inputNanoCny"`
	CachedNanoCny       int    `json:"cachedNanoCny"`
	OutputNanoCny       int    `json:"outputNanoCny"`
	AnswerSupported     bool   `json:"answerSupported"`
	StructuredSupported bool   `json:"structuredSupported"`
}

// Decimal strings preserve token totals and nano-CNY beyond JS safe integers.
type TokensDTO struct {
	Input     string `json:"input"`
	Output    string `json:"output"`
	Cached    string `json:"cached"`
	Reasoning string `json:"reasoning"`
	Total     string `json:"total"`
}
type UsageSummaryDTO struct {
	Attempts       uint64     `json:"attempts"`
	InFlight       uint64     `json:"inFlight"`
	Finished       uint64     `json:"finished"`
	Failed         uint64     `json:"failed"`
	ValidUsage     uint64     `json:"validUsage"`
	Tokens         *TokensDTO `json:"tokens"`
	EstimatedCalls uint64     `json:"estimatedCalls"`
	MissingUsage   uint64     `json:"missingUsage"`
	MissingPrice   uint64     `json:"missingPrice"`
	PricedTokens   *TokensDTO `json:"pricedTokens"`
	CostNanoCny    *string    `json:"costNanoCny"`
	Overflow       bool       `json:"overflow"`
}
type ReplySavingsDTO struct {
	Hits          uint64     `json:"hits"`
	EstimatedHits uint64     `json:"estimatedHits"`
	UnknownHits   uint64     `json:"unknownHits"`
	PricedTokens  *TokensDTO `json:"pricedTokens"`
	SavedNanoCny  *string    `json:"savedNanoCny"`
	Overflow      bool       `json:"overflow"`
}
type AdmissionDTO struct {
	Enabled bool              `json:"enabled"`
	Chat    AdmissionGroupDTO `json:"chat"`
	Title   AdmissionGroupDTO `json:"title"`
	Search  AdmissionGroupDTO `json:"search"`
}
type AdmissionGroupDTO struct {
	Allowed     uint64 `json:"allowed"`
	Minute      uint64 `json:"minute"`
	Day         uint64 `json:"day"`
	Concurrency uint64 `json:"concurrency"`
	Capacity    uint64 `json:"capacity"`
	Unavailable uint64 `json:"unavailable"`
}

func presentTokens(t aiusage.Tokens) *TokensDTO {
	return &TokensDTO{
		Input: strconv.FormatUint(t.Input, 10), Output: strconv.FormatUint(t.Output, 10),
		Cached: strconv.FormatUint(t.Cached, 10), Reasoning: strconv.FormatUint(t.Reasoning, 10),
		Total: strconv.FormatUint(t.Input+t.Output, 10),
	}
}
func presentEstimate(e aiusage.Estimate) (*TokensDTO, *string) {
	if e.Samples == 0 || e.Overflow {
		return nil, nil
	}
	amount := strconv.FormatUint(e.Nano, 10)
	return presentTokens(e.Tokens), &amount
}
func presentUsageSummary(s aiusage.Summary) UsageSummaryDTO {
	row := UsageSummaryDTO{
		Attempts: s.Attempts, Finished: s.Finished, InFlight: s.Attempts - s.Finished, Failed: s.Failed, ValidUsage: s.Valid,
		MissingUsage: s.MissingUsage, MissingPrice: s.MissingPrice, EstimatedCalls: s.Priced.Samples,
		Overflow: s.Overflow || s.Priced.Overflow,
	}
	if !s.Overflow {
		if s.Valid > 0 {
			row.Tokens = presentTokens(s.Tokens)
		}
		row.PricedTokens, row.CostNanoCny = presentEstimate(s.Priced)
	}
	return row
}
func presentUsage(s aiusage.Snapshot) *AIUsageDTO {
	if s.Since.IsZero() {
		return nil
	}
	savings := s.ReplySavings
	tokens, nano := presentEstimate(savings)
	adm := s.Admission
	return &AIUsageDTO{
		Since: s.Since.UTC().Format(time.RFC3339),
		PriceBasis: PriceBasisDTO{
			Version: aiusage.Basis, AsOf: aiusage.PriceDate, Model: aiusage.Model, Region: "北京",
			InputNanoCny: aiusage.InputNano, CachedNanoCny: aiusage.CachedNano, OutputNanoCny: aiusage.OutputNano,
			AnswerSupported: s.Rates[aiusage.Answer], StructuredSupported: s.Rates[aiusage.Structured],
		},
		Total: presentUsageSummary(s.Total),
		Sources: map[string]UsageSummaryDTO{
			"chat":      presentUsageSummary(s.Sources[aiusage.Chat]),
			"title":     presentUsageSummary(s.Sources[aiusage.Title]),
			"live_eval": presentUsageSummary(s.Sources[aiusage.LiveEval]),
			"other":     presentUsageSummary(s.Sources[aiusage.Other]),
		},
		ReplySavings: ReplySavingsDTO{
			Hits: savings.Samples + s.UnpricedHits, EstimatedHits: savings.Samples, UnknownHits: s.UnpricedHits,
			PricedTokens: tokens, SavedNanoCny: nano, Overflow: savings.Overflow,
		},
		Admission: AdmissionDTO{Enabled: adm.Enabled, Chat: AdmissionGroupDTO(adm.Chat), Title: AdmissionGroupDTO(adm.Title), Search: AdmissionGroupDTO(adm.Search)},
	}
}
