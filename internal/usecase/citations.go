package usecase

import (
	"fmt"
	"net/url"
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

type MessageMetadata struct {
	DeepSearch bool            `json:"deepSearch,omitempty"`
	Citations  []Citation      `json:"citations,omitempty"`
	Progress   []ProgressEvent `json:"progress,omitempty"`
}

const externalWebPromptPrefix = "[外网资讯，非站内售价]"

// CitationRenumberer transforms inline [ev_X] markers into 1-based [1]..[K]
// markers in order of first appearance, strips unissued [ev_99] markers, and
// handles arbitrary token boundaries during SSE streaming.
type CitationRenumberer struct {
	valid         map[string]Evidence
	assignedIndex map[string]int
	ordered       []Citation
	pending       string
}

func NewCitationRenumberer(evidence []Evidence) *CitationRenumberer {
	valid := make(map[string]Evidence, len(evidence))
	for _, ev := range evidence {
		if id := strings.TrimSpace(ev.ID); id != "" {
			valid[id] = ev
		}
	}
	return &CitationRenumberer{
		valid:         valid,
		assignedIndex: make(map[string]int, len(valid)),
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

func (r *CitationRenumberer) drain(eof bool) string {
	if r.pending == "" {
		return ""
	}
	const prefix = "[ev_"
	var out strings.Builder
	s := r.pending
	pos := 0

	for pos < len(s) {
		rel := strings.IndexByte(s[pos:], '[')
		if rel < 0 {
			out.WriteString(s[pos:])
			pos = len(s)
			break
		}
		openIdx := pos + rel
		if openIdx > pos {
			out.WriteString(s[pos:openIdx])
			pos = openIdx
		}

		rem := s[openIdx:]
		mismatch := false
		for i := 1; i < len(rem) && i < len(prefix); i++ {
			if rem[i] != prefix[i] {
				mismatch = true
				break
			}
		}
		if mismatch {
			out.WriteByte('[')
			pos = openIdx + 1
			continue
		}
		if len(rem) <= len(prefix) {
			if eof {
				out.WriteString(rem)
				pos = len(s)
			}
			break
		}

		// rem starts with "[ev_" and has at least 1 byte after prefix.
		if rem[len(prefix)] < '1' || rem[len(prefix)] > '9' {
			out.WriteByte('[')
			pos = openIdx + 1
			continue
		}

		j := len(prefix) + 1
		for j < len(rem) && rem[j] >= '0' && rem[j] <= '9' && (j-len(prefix)) <= 12 {
			j++
		}
		if j == len(rem) {
			if eof {
				out.WriteString(rem)
				pos = len(s)
			}
			break
		}
		if rem[j] != ']' || (j-len(prefix)) > 12 {
			out.WriteByte('[')
			pos = openIdx + 1
			continue
		}

		// Matched complete "[ev_<digits>]" token.
		id := rem[1:j]
		pos = openIdx + j + 1
		if ev, ok := r.valid[id]; ok {
			idx, exists := r.assignedIndex[id]
			if !exists {
				idx = len(r.ordered) + 1
				r.assignedIndex[id] = idx
				r.ordered = append(r.ordered, buildCitation(idx, ev))
			}
			out.WriteString(fmt.Sprintf("[%d]", idx))
		}
	}

	r.pending = s[pos:]
	return out.String()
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
	if strings.HasPrefix(trimmed, externalWebPromptPrefix) {
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, externalWebPromptPrefix))
	}
	collapsed := strings.Join(strings.Fields(trimmed), " ")
	if maxRunes <= 0 || utf8.RuneCountInString(collapsed) <= maxRunes {
		return collapsed
	}
	runes := []rune(collapsed)
	return strings.TrimSpace(string(runes[:maxRunes])) + "..."
}
