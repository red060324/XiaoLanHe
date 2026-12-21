package usecase

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Citation struct {
	Index   int    `json:"index"`
	ID      string `json:"id"`
	Source  string `json:"source"`
	Title   string `json:"title"`
	URL     string `json:"url,omitempty"`
	Domain  string `json:"domain,omitempty"`
	Snippet string `json:"snippet,omitempty"`
}

type ProgressEvent struct {
	StepID string `json:"stepId"`
	Phase  string `json:"phase"`
	Status string `json:"status"`
	Round  int    `json:"round"`
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
	Domain string `json:"domain,omitempty"`
	Count  int    `json:"count,omitempty"`
}

const (
	DegradeReasonTriageFallback        = "triage_fallback"
	DegradeReasonRetrievalPartial      = "retrieval_partial"
	DegradeReasonRetrievalAllFailed    = "retrieval_all_failed"
	DegradeReasonReplanFallback        = "replan_fallback"
	DegradeReasonDeepSearchFallback    = "deep_search_fallback"
	DegradeReasonDeepSearchPartial     = "deep_search_partial"
	DegradeReasonDeepSearchAllFailed   = "deep_search_all_failed"
	DegradeReasonDeepSearchInterrupted = "deep_search_interrupted"
)

var allowedDegradeReasons = map[string]struct{}{
	DegradeReasonTriageFallback:        {},
	DegradeReasonRetrievalPartial:      {},
	DegradeReasonRetrievalAllFailed:    {},
	DegradeReasonReplanFallback:        {},
	DegradeReasonDeepSearchFallback:    {},
	DegradeReasonDeepSearchPartial:     {},
	DegradeReasonDeepSearchAllFailed:   {},
	DegradeReasonDeepSearchInterrupted: {},
}

func NormalizeDegradeReasons(reasons []string) []string {
	if len(reasons) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(reasons))
	out := make([]string, 0, len(reasons))
	for _, r := range reasons {
		key := strings.TrimSpace(r)
		if _, ok := allowedDegradeReasons[key]; !ok {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

type MessageMetadata struct {
	DeepSearch     bool            `json:"deepSearch,omitempty"`
	Citations      []Citation      `json:"citations,omitempty"`
	Progress       []ProgressEvent `json:"progress,omitempty"`
	Degraded       *bool           `json:"degraded,omitempty"`
	DegradeReasons []string        `json:"degradeReasons,omitempty"`
}

var internalWebPromptPrefixes = []string{
	"[外网资讯，非站内售价]",
	"[外网权威正文，非站内售价]",
}

type citationRef struct {
	isID     bool
	id       string
	oneBased int
}

type bracketParseKind int

const (
	bracketNotCitation bracketParseKind = iota
	bracketNeedMore
	bracketCitation
)

// CitationRenumberer transforms inline [1], [1, 2] / [1、2], and legacy [ev_X]
// markers into sequential 1-based [1]..[K] markers in order of first appearance,
// strips out-of-range markers (e.g. [99], [ev_99]), leaves fenced and inline
// code spans untouched, and handles arbitrary token boundaries during SSE streaming.
type CitationRenumberer struct {
	byOneBased    []Evidence
	byID          map[string]Evidence
	assignedIndex map[string]int
	ordered       []Citation
	pending       string
	inFence       bool
	inlineTickLen int
}

func NewCitationRenumberer(evidence []Evidence) *CitationRenumberer {
	byOneBased := make([]Evidence, len(evidence))
	copy(byOneBased, evidence)
	byID := make(map[string]Evidence, len(evidence))
	for _, ev := range evidence {
		if id := strings.TrimSpace(ev.ID); id != "" {
			byID[id] = ev
		}
	}
	return &CitationRenumberer{
		byOneBased:    byOneBased,
		byID:          byID,
		assignedIndex: make(map[string]int, len(evidence)),
	}
}

func RenumberAnswerCitations(text string, evidence []Evidence) (string, []Citation) {
	r := NewCitationRenumberer(evidence)
	var b strings.Builder
	b.WriteString(r.Push(text))
	b.WriteString(r.Flush())
	return b.String(), r.Citations()
}

func (r *CitationRenumberer) Push(chunk string) string {
	if chunk == "" {
		return ""
	}
	r.pending += chunk
	return r.drain(false)
}

func (r *CitationRenumberer) Flush() string {
	return r.drain(true)
}

func (r *CitationRenumberer) Citations() []Citation {
	if len(r.ordered) == 0 {
		return nil
	}
	out := make([]Citation, len(r.ordered))
	copy(out, r.ordered)
	return out
}

func (r *CitationRenumberer) resolveRef(ref citationRef) (Evidence, string, bool) {
	if ref.isID {
		ev, ok := r.byID[ref.id]
		if !ok {
			return Evidence{}, "", false
		}
		return ev, "id:" + ref.id, true
	}
	if ref.oneBased < 1 || ref.oneBased > len(r.byOneBased) {
		return Evidence{}, "", false
	}
	ev := r.byOneBased[ref.oneBased-1]
	if id := strings.TrimSpace(ev.ID); id != "" {
		return ev, "id:" + id, true
	}
	return ev, fmt.Sprintf("pos:%d", ref.oneBased), true
}

func (r *CitationRenumberer) drain(eof bool) string {
	if r.pending == "" {
		return ""
	}
	var out strings.Builder
	s := r.pending
	pos := 0

	for pos < len(s) {
		if r.inFence {
			rel := strings.IndexByte(s[pos:], '`')
			if rel < 0 {
				out.WriteString(s[pos:])
				pos = len(s)
				break
			}
			if rel > 0 {
				out.WriteString(s[pos : pos+rel])
				pos += rel
			}
			k := countBackticks(s[pos:])
			if pos+k == len(s) && !eof {
				break
			}
			out.WriteString(s[pos : pos+k])
			pos += k
			if k >= 3 {
				r.inFence = false
			}
			continue
		}

		if r.inlineTickLen > 0 {
			relTick := strings.IndexByte(s[pos:], '`')
			relBreak := strings.Index(s[pos:], "\n\n")
			if relBreak >= 0 && (relTick < 0 || relBreak < relTick) {
				out.WriteString(s[pos : pos+relBreak+2])
				pos += relBreak + 2
				r.inlineTickLen = 0
				continue
			}
			if relTick < 0 {
				if !eof && strings.HasSuffix(s[pos:], "\n") {
					out.WriteString(s[pos : len(s)-1])
					pos = len(s) - 1
					break
				}
				out.WriteString(s[pos:])
				pos = len(s)
				break
			}
			if relTick > 0 {
				out.WriteString(s[pos : pos+relTick])
				pos += relTick
			}
			k := countBackticks(s[pos:])
			if pos+k == len(s) && !eof {
				break
			}
			out.WriteString(s[pos : pos+k])
			pos += k
			if k == r.inlineTickLen {
				r.inlineTickLen = 0
			}
			continue
		}

		relSpecial := strings.IndexAny(s[pos:], "`[")
		if relSpecial < 0 {
			out.WriteString(s[pos:])
			pos = len(s)
			break
		}
		if relSpecial > 0 {
			out.WriteString(s[pos : pos+relSpecial])
			pos += relSpecial
		}

		if s[pos] == '`' {
			k := countBackticks(s[pos:])
			if pos+k == len(s) && !eof {
				break
			}
			out.WriteString(s[pos : pos+k])
			pos += k
			if k >= 3 {
				r.inFence = true
			} else {
				r.inlineTickLen = k
			}
			continue
		}

		// s[pos] == '['
		kind, refs, endLen := parseBracketCitation(s[pos:], eof)
		if kind == bracketNeedMore {
			break
		}
		if kind == bracketNotCitation {
			out.WriteByte('[')
			pos++
			continue
		}

		pos += endLen
		for _, ref := range refs {
			if ev, key, ok := r.resolveRef(ref); ok {
				idx, exists := r.assignedIndex[key]
				if !exists {
					idx = len(r.ordered) + 1
					r.assignedIndex[key] = idx
					r.ordered = append(r.ordered, buildCitation(idx, ev))
				}
				out.WriteString(fmt.Sprintf("[%d]", idx))
			}
		}
	}

	r.pending = s[pos:]
	return out.String()
}

func countBackticks(s string) int {
	k := 0
	for k < len(s) && s[k] == '`' {
		k++
	}
	return k
}

func parseBracketCitation(rem string, eof bool) (bracketParseKind, []citationRef, int) {
	if len(rem) <= 1 {
		if eof {
			return bracketNotCitation, nil, 0
		}
		return bracketNeedMore, nil, 0
	}

	// Branch A: Legacy [ev_<digits>]
	const evPrefix = "[ev_"
	if rem[1] == 'e' {
		for i := 1; i < len(rem) && i < len(evPrefix); i++ {
			if rem[i] != evPrefix[i] {
				return bracketNotCitation, nil, 0
			}
		}
		if len(rem) <= len(evPrefix) {
			if eof {
				return bracketNotCitation, nil, 0
			}
			return bracketNeedMore, nil, 0
		}
		if rem[len(evPrefix)] < '1' || rem[len(evPrefix)] > '9' {
			return bracketNotCitation, nil, 0
		}
		j := len(evPrefix) + 1
		for j < len(rem) && rem[j] >= '0' && rem[j] <= '9' && (j-len(evPrefix)) <= 12 {
			j++
		}
		if j == len(rem) {
			if eof {
				return bracketNotCitation, nil, 0
			}
			return bracketNeedMore, nil, 0
		}
		if rem[j] != ']' || (j-len(evPrefix)) > 12 {
			return bracketNotCitation, nil, 0
		}
		endLen := j + 1
		if len(rem) == endLen && !eof {
			return bracketNeedMore, nil, 0
		}
		if len(rem) > endLen && rem[endLen] == '(' {
			return bracketNotCitation, nil, 0
		}
		return bracketCitation, []citationRef{{isID: true, id: rem[1:j]}}, endLen
	}

	// Branch B: 1-based numeric [1], [12], or multi-citations [1, 2] / [1、2]
	if rem[1] < '1' || rem[1] > '9' {
		return bracketNotCitation, nil, 0
	}

	const chineseComma = "、"
	j := 1
	var refs []citationRef
	for {
		if j >= len(rem) {
			if eof {
				return bracketNotCitation, nil, 0
			}
			return bracketNeedMore, nil, 0
		}
		if rem[j] < '1' || rem[j] > '9' {
			return bracketNotCitation, nil, 0
		}
		numStart := j
		j++
		for j < len(rem) && rem[j] >= '0' && rem[j] <= '9' {
			j++
		}
		digits := j - numStart
		// Keep citation indices 1..99 (1-2 digits) so 4-digit years like [2026] stay literal.
		if digits > 2 {
			return bracketNotCitation, nil, 0
		}
		if j == len(rem) {
			if eof {
				return bracketNotCitation, nil, 0
			}
			return bracketNeedMore, nil, 0
		}
		n, err := strconv.Atoi(rem[numStart:j])
		if err != nil || n < 1 {
			return bracketNotCitation, nil, 0
		}
		refs = append(refs, citationRef{oneBased: n})
		if len(refs) > 8 {
			return bracketNotCitation, nil, 0
		}

		for j < len(rem) && rem[j] == ' ' {
			j++
		}
		if j == len(rem) {
			if eof {
				return bracketNotCitation, nil, 0
			}
			return bracketNeedMore, nil, 0
		}
		if rem[j] == ']' {
			endLen := j + 1
			if len(rem) == endLen && !eof {
				return bracketNeedMore, nil, 0
			}
			if len(rem) > endLen && rem[endLen] == '(' {
				return bracketNotCitation, nil, 0
			}
			return bracketCitation, refs, endLen
		}
		if rem[j] == ',' {
			j++
		} else if strings.HasPrefix(rem[j:], chineseComma) {
			j += len(chineseComma)
		} else {
			if !eof && len(rem)-j < len(chineseComma) && strings.HasPrefix(chineseComma, rem[j:]) {
				return bracketNeedMore, nil, 0
			}
			return bracketNotCitation, nil, 0
		}
		for j < len(rem) && rem[j] == ' ' {
			j++
		}
	}
}

func buildCitation(index int, ev Evidence) Citation {
	safeURL, domain := sanitizeCitationURL(ev.URL)
	title := strings.Join(strings.Fields(ev.Title), " ")
	if title == "" {
		if domain != "" {
			title = domain
		} else if strings.TrimSpace(ev.Source) != "" {
			title = strings.TrimSpace(ev.Source)
		} else {
			title = "参考来源"
		}
	}
	snippet := cleanCitationSnippet(ev.Content, 220)
	return Citation{
		Index:   index,
		ID:      ev.ID,
		Source:  normalizeCitationSource(ev.Source, safeURL),
		Title:   title,
		URL:     safeURL,
		Domain:  domain,
		Snippet: snippet,
	}
}

func sanitizeCitationURL(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || parsed.User != nil {
		return "", ""
	}
	if parsed.IsAbs() {
		scheme := strings.ToLower(parsed.Scheme)
		if (scheme != "http" && scheme != "https") || parsed.Host == "" {
			return "", ""
		}
		domain := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
		return parsed.String(), domain
	}
	if strings.HasPrefix(parsed.Path, "/api/") {
		return parsed.String(), ""
	}
	return "", ""
}

func normalizeCitationSource(source, safeURL string) string {
	s := strings.ToLower(strings.TrimSpace(source))
	switch s {
	case "catalog", "lightrag", "forum", "web":
		return s
	}
	if strings.HasPrefix(safeURL, "http://") || strings.HasPrefix(safeURL, "https://") {
		return "web"
	}
	if s == "" {
		return "web"
	}
	return s
}

func cleanCitationSnippet(content string, maxRunes int) string {
	trimmed := strings.TrimSpace(content)
	for {
		stripped := false
		for _, pfx := range internalWebPromptPrefixes {
			if strings.HasPrefix(trimmed, pfx) {
				trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, pfx))
				stripped = true
			}
		}
		if !stripped {
			break
		}
	}
	collapsed := strings.Join(strings.Fields(trimmed), " ")
	if maxRunes <= 0 || utf8.RuneCountInString(collapsed) <= maxRunes {
		return collapsed
	}
	runes := []rune(collapsed)
	return strings.TrimSpace(string(runes[:maxRunes])) + "..."
}
