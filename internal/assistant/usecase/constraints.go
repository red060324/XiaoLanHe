package usecase

import (
	"fmt"
	"sort"
	"strings"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
)

type CandidateEvaluation struct {
	Game               catalogentity.Game `json:"-"`
	SubjectID          string             `json:"subjectId"`
	Name               string             `json:"name"`
	Eligible           bool               `json:"eligible"`
	MatchedConstraints []string           `json:"matchedConstraints"`
	UnmetHard          []string           `json:"unmetHard,omitempty"`
	Assumptions        []string           `json:"assumptions,omitempty"`
	BestEdition        string             `json:"bestEdition,omitempty"`
	BestPriceMinor     *int64             `json:"bestPriceMinor,omitempty"`
	Currency           string             `json:"currency,omitempty"`
	Region             string             `json:"region,omitempty"`
	SoftScore          int                `json:"softScore"`
	EvidenceIDs        []string           `json:"evidenceIds,omitempty"`
}

type ConstraintEvaluationResult struct {
	Eligible []CandidateEvaluation `json:"eligible"`
	Rejected []CandidateEvaluation `json:"rejected"`
}

// EvaluateCatalogCandidates deterministically enforces hard user constraints
// (already owned, hard max_price budget, known platform mismatch) and ranks
// eligible candidates by soft preference match and price.
func EvaluateCatalogCandidates(
	games []catalogentity.Game,
	eff entity.EffectiveConstraints,
	evidenceBySlug map[string]string,
) ConstraintEvaluationResult {
	eligible := make([]CandidateEvaluation, 0, len(games))
	rejected := make([]CandidateEvaluation, 0, len(games))

	for _, game := range games {
		eval := CandidateEvaluation{
			Game:               game,
			SubjectID:          game.Slug,
			Name:               game.Name,
			Eligible:           true,
			MatchedConstraints: []string{},
		}
		if evID := evidenceBySlug[game.Slug]; evID != "" {
			eval.EvidenceIDs = []string{evID}
		}

		// Hard rule 1: never recommend already owned games.
		if game.Owned {
			eval.Eligible = false
			eval.UnmetHard = append(eval.UnmetHard, "already_owned")
		}

		// Pick best priced edition matching currency/region if available.
		bestEd, bestPrice := pickBestOffer(game, eff.Region, eff.Currency)
		if bestPrice != nil {
			val := bestPrice.AmountMinor
			eval.BestEdition = bestEd
			eval.BestPriceMinor = &val
			eval.Currency = bestPrice.Currency
			eval.Region = bestPrice.Region
		}

		// Hard rule 2: max_price budget must be strictly satisfied.
		if eff.MaxPriceMinor != nil {
			if bestPrice == nil {
				eval.Eligible = false
				eval.UnmetHard = append(eval.UnmetHard, "price_unavailable")
			} else if bestPrice.AmountMinor <= *eff.MaxPriceMinor {
				eval.MatchedConstraints = append(eval.MatchedConstraints, "max_price")
			} else {
				eval.Eligible = false
				eval.UnmetHard = append(eval.UnmetHard, "max_price")
			}
		}

		// Hard rule 3: platform constraint.
		if len(eff.Platforms) > 0 {
			if len(game.Platforms) == 0 {
				eval.Assumptions = append(eval.Assumptions, "站内目录暂未标注该游戏支持平台，需购买前确认平台兼容性")
			} else if hasPlatformOverlap(game.Platforms, eff.Platforms) {
				eval.MatchedConstraints = append(eval.MatchedConstraints, "platform")
				eval.SoftScore += 2
			} else {
				eval.Eligible = false
				eval.UnmetHard = append(eval.UnmetHard, "platform")
			}
		}

		if eff.Region != "" && bestPrice != nil && (strings.EqualFold(bestPrice.Region, eff.Region) || strings.EqualFold(bestPrice.Region, "GLOBAL")) {
			eval.MatchedConstraints = append(eval.MatchedConstraints, "region")
			eval.SoftScore++
		}

		// Soft genre & disliked tag scoring.
		searchable := strings.ToLower(game.Name + " " + game.Summary + " " + game.Description)
		for _, genre := range eff.SoftGenres {
			if genre != "" && strings.Contains(searchable, genre) {
				eval.MatchedConstraints = append(eval.MatchedConstraints, "genre:"+genre)
				eval.SoftScore += 2
			}
		}
		for _, disliked := range eff.DislikedTags {
			if disliked != "" && strings.Contains(searchable, disliked) {
				eval.SoftScore -= 3
			}
		}

		if eval.Eligible {
			eligible = append(eligible, eval)
		} else {
			rejected = append(rejected, eval)
		}
	}

	sort.Slice(eligible, func(i, j int) bool {
		if eligible[i].SoftScore != eligible[j].SoftScore {
			return eligible[i].SoftScore > eligible[j].SoftScore
		}
		pi, pj := int64(1<<62), int64(1<<62)
		if eligible[i].BestPriceMinor != nil {
			pi = *eligible[i].BestPriceMinor
		}
		if eligible[j].BestPriceMinor != nil {
			pj = *eligible[j].BestPriceMinor
		}
		if pi != pj {
			return pi < pj
		}
		return eligible[i].Game.ID < eligible[j].Game.ID
	})

	return ConstraintEvaluationResult{Eligible: eligible, Rejected: rejected}
}

func pickBestOffer(game catalogentity.Game, region, currency string) (string, *catalogentity.Price) {
	var bestEd string
	var best *catalogentity.Price
	for _, ed := range game.Editions {
		for i := range ed.Prices {
			p := ed.Prices[i]
			if currency != "" && !strings.EqualFold(p.Currency, currency) {
				continue
			}
			if region != "" && !strings.EqualFold(p.Region, region) && !strings.EqualFold(p.Region, "GLOBAL") {
				continue
			}
			if best == nil || p.AmountMinor < best.AmountMinor {
				cp := p
				best = &cp
				bestEd = ed.Name
			}
		}
	}
	if best == nil {
		// Fallback to any available price when currency/region wasn't constrained.
		if region == "" && currency == "" {
			for _, ed := range game.Editions {
				for i := range ed.Prices {
					p := ed.Prices[i]
					if best == nil || p.AmountMinor < best.AmountMinor {
						cp := p
						best = &cp
						bestEd = ed.Name
					}
				}
			}
		}
	}
	return bestEd, best
}

func hasPlatformOverlap(gamePlatforms, wanted []string) bool {
	set := make(map[string]bool, len(gamePlatforms))
	for _, p := range gamePlatforms {
		set[strings.ToLower(strings.TrimSpace(p))] = true
	}
	for _, w := range wanted {
		if set[strings.ToLower(strings.TrimSpace(w))] {
			return true
		}
	}
	return false
}

func FormatCatalogEvidenceContent(game catalogentity.Game) string {
	var b strings.Builder
	fmt.Fprintf(&b, "游戏：《%s》（slug=%s）", game.Name, game.Slug)
	if len(game.Platforms) > 0 {
		fmt.Fprintf(&b, " | 支持平台：%s", strings.Join(game.Platforms, ", "))
	}
	if game.Owned {
		b.WriteString(" | 当前账号状态：已拥有")
	}
	if strings.TrimSpace(game.Summary) != "" {
		fmt.Fprintf(&b, " | 简介：%s", strings.TrimSpace(game.Summary))
	}
	if len(game.Editions) > 0 {
		parts := make([]string, 0, len(game.Editions))
		for _, ed := range game.Editions {
			if len(ed.Prices) == 0 {
				parts = append(parts, fmt.Sprintf("%s（暂无当前区服报价）", ed.Name))
				continue
			}
			priceParts := make([]string, 0, len(ed.Prices))
			for _, p := range ed.Prices {
				priceParts = append(priceParts, fmt.Sprintf("%s %s %.2f", p.Region, p.Currency, float64(p.AmountMinor)/100.0))
			}
			ownedTag := ""
			if ed.Owned {
				ownedTag = "[已购]"
			}
			parts = append(parts, fmt.Sprintf("%s%s: %s", ed.Name, ownedTag, strings.Join(priceParts, " / ")))
		}
		fmt.Fprintf(&b, " | 版本与报价：%s", strings.Join(parts, "；"))
	} else {
		b.WriteString(" | 版本与报价：站内暂无在售版本报价")
	}
	return b.String()
}
