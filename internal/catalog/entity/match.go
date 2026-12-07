package entity

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type DisambiguationStatus string

const (
	DisambiguationExact          DisambiguationStatus = "exact"
	DisambiguationConfirmSingle  DisambiguationStatus = "confirm_single"
	DisambiguationChooseMultiple DisambiguationStatus = "choose_multiple"
	DisambiguationNone           DisambiguationStatus = "none"
)

type MatchCandidate struct {
	Game        Game
	Score       float64
	MatchKind   string
	MatchedTerm string
}

type DisambiguationResult struct {
	Status     DisambiguationStatus
	Exact      *Game
	Candidates []MatchCandidate
}

var (
	sequelTokenPattern = regexp.MustCompile(`(?i)\b([0-9]+|ii|iii|iv|v|vi|remake|remastered|definitive)\b|([0-9]+|重制版|重置版|终极版|典藏版|续作)`)
	stripReplacer      = strings.NewReplacer(
		"《", "", "》", "", "「", "", "」", "", "【", "", "】", "",
		":", " ", "：", " ", "-", " ", "_", " ", "·", " ", "—", " ",
	)
)

// ResolveDisambiguation matches a user game query against catalog games using
// exact slug/name, exact alias, substring containment, and Levenshtein distance
// while preserving sequel/edition distinguishing tokens.
func ResolveDisambiguation(query string, games []Game) DisambiguationResult {
	normQuery := normalizeSearchText(query)
	if utf8.RuneCountInString(normQuery) < 2 {
		return DisambiguationResult{Status: DisambiguationNone}
	}
	querySequel := extractSequelSignature(normQuery)

	exactMatches := make([]MatchCandidate, 0, 2)
	aliasMatches := make([]MatchCandidate, 0, 2)
	fuzzyMatches := make([]MatchCandidate, 0, len(games))

	for _, game := range games {
		normSlug := normalizeSearchText(game.Slug)
		normName := normalizeSearchText(game.Name)

		if normQuery == normSlug && normSlug != "" {
			exactMatches = append(exactMatches, MatchCandidate{Game: game, Score: 1.0, MatchKind: "exact_slug", MatchedTerm: game.Slug})
			continue
		}
		if normQuery == normName && normName != "" {
			exactMatches = append(exactMatches, MatchCandidate{Game: game, Score: 1.0, MatchKind: "exact_name", MatchedTerm: game.Name})
			continue
		}

		aliasExact := false
		for _, alias := range game.Aliases {
			normAlias := normalizeSearchText(alias)
			if normAlias != "" && normQuery == normAlias {
				aliasMatches = append(aliasMatches, MatchCandidate{Game: game, Score: 0.98, MatchKind: "alias", MatchedTerm: alias})
				aliasExact = true
				break
			}
		}
		if aliasExact {
			continue
		}

		bestScore, bestKind, bestTerm := scoreCandidateTerms(normQuery, querySequel, game)
		if bestScore >= 0.55 {
			fuzzyMatches = append(fuzzyMatches, MatchCandidate{
				Game:        game,
				Score:       bestScore,
				MatchKind:   bestKind,
				MatchedTerm: bestTerm,
			})
		}
	}

	if len(exactMatches) == 1 {
		exact := exactMatches[0].Game
		return DisambiguationResult{Status: DisambiguationExact, Exact: &exact, Candidates: exactMatches}
	}
	if len(exactMatches) > 1 {
		sortCandidates(exactMatches)
		return DisambiguationResult{Status: DisambiguationChooseMultiple, Candidates: capCandidates(exactMatches, 3)}
	}
	if len(aliasMatches) == 1 {
		exact := aliasMatches[0].Game
		return DisambiguationResult{Status: DisambiguationExact, Exact: &exact, Candidates: aliasMatches}
	}
	if len(aliasMatches) > 1 {
		sortCandidates(aliasMatches)
		return DisambiguationResult{Status: DisambiguationChooseMultiple, Candidates: capCandidates(aliasMatches, 3)}
	}
	if len(fuzzyMatches) == 0 {
		return DisambiguationResult{Status: DisambiguationNone}
	}

	sortCandidates(fuzzyMatches)
	top := fuzzyMatches[0]
	if top.Score >= 0.72 && (len(fuzzyMatches) == 1 || top.Score-fuzzyMatches[1].Score >= 0.15) {
		return DisambiguationResult{Status: DisambiguationConfirmSingle, Candidates: []MatchCandidate{top}}
	}
	return DisambiguationResult{Status: DisambiguationChooseMultiple, Candidates: capCandidates(fuzzyMatches, 3)}
}

func scoreCandidateTerms(normQuery, querySequel string, game Game) (float64, string, string) {
	terms := make([]struct {
		raw  string
		norm string
		kind string
	}, 0, 2+len(game.Aliases))
	if norm := normalizeSearchText(game.Name); norm != "" {
		terms = append(terms, struct {
			raw  string
			norm string
			kind string
		}{raw: game.Name, norm: norm, kind: "name"})
	}
	if norm := normalizeSearchText(game.Slug); norm != "" {
		terms = append(terms, struct {
			raw  string
			norm string
			kind string
		}{raw: game.Slug, norm: norm, kind: "slug"})
	}
	for _, alias := range game.Aliases {
		if norm := normalizeSearchText(alias); norm != "" {
			terms = append(terms, struct {
				raw  string
				norm string
				kind string
			}{raw: alias, norm: norm, kind: "alias"})
		}
	}

	bestScore := 0.0
	bestKind := ""
	bestTerm := ""
	qCompact := compactSpaces(normQuery)
	qRunes := []rune(qCompact)

	for _, term := range terms {
		tCompact := compactSpaces(term.norm)
		tRunes := []rune(tCompact)
		if len(tRunes) == 0 {
			continue
		}
		score := 0.0
		kind := "fuzzy"
		if strings.Contains(tCompact, qCompact) || strings.Contains(qCompact, tCompact) {
			shorter := float64(min(len(qRunes), len(tRunes)))
			longer := float64(max(len(qRunes), len(tRunes)))
			ratio := shorter / longer
			if shorter >= 2 {
				score = 0.65 + 0.30*ratio
				kind = "substring"
			}
		}
		dist := levenshteinRunes(qRunes, tRunes)
		maxLen := max(len(qRunes), len(tRunes))
		editSim := 1.0 - float64(dist)/float64(maxLen)
		if editSim > score {
			score = editSim
			kind = "fuzzy"
		}
		termSequel := extractSequelSignature(term.norm)
		if querySequel != termSequel {
			// Penalize sequel/edition mismatch so "游戏" doesn't silently match "游戏2"
			// with high confidence, while keeping it eligible as a confirmation option.
			score *= 0.80
		}
		if score > bestScore {
			bestScore = score
			bestKind = kind
			bestTerm = term.raw
		}
	}
	return bestScore, bestKind, bestTerm
}

func normalizeSearchText(raw string) string {
	replaced := stripReplacer.Replace(strings.TrimSpace(raw))
	var b strings.Builder
	b.Grow(len(replaced))
	lastSpace := false
	for _, r := range strings.ToLower(replaced) {
		if unicode.IsSpace(r) {
			if !lastSpace && b.Len() > 0 {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

func compactSpaces(value string) string {
	return strings.ReplaceAll(value, " ", "")
}

func extractSequelSignature(norm string) string {
	matches := sequelTokenPattern.FindAllString(norm, -1)
	if len(matches) == 0 {
		return ""
	}
	for i := range matches {
		matches[i] = strings.ToLower(strings.TrimSpace(matches[i]))
	}
	sort.Strings(matches)
	return strings.Join(matches, "|")
}

func levenshteinRunes(a, b []rune) int {
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			curr[j] = min(prev[j]+1, min(curr[j-1]+1, prev[j-1]+cost))
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func sortCandidates(values []MatchCandidate) {
	sort.Slice(values, func(i, j int) bool {
		if values[i].Score != values[j].Score {
			return values[i].Score > values[j].Score
		}
		if values[i].Game.ID != values[j].Game.ID {
			return values[i].Game.ID < values[j].Game.ID
		}
		return values[i].Game.Slug < values[j].Game.Slug
	})
}

func capCandidates(values []MatchCandidate, limit int) []MatchCandidate {
	if len(values) <= limit {
		return values
	}
	return values[:limit]
}
