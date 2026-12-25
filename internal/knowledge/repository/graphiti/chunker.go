package graphiti

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	DefaultChunkMinRunes = 600
	DefaultChunkMaxRunes = 1200
	maxEpisodeTokens     = 512
	maxQueryTokens       = 64
)

// ParsedEnvelope captures metadata headers and markdown body from a normalized
// XiaoLanHe-Knowledge-v1 envelope.
type ParsedEnvelope struct {
	Title        string
	SourceType   string
	GameCode     string
	RegionCode   string
	PatchVersion string
	PatchTime    *time.Time
	Body         string
}

// EpisodeChunk is one Go-chunked Markdown chapter ready for PG persistence and
// 1:1 Graphiti episode ingestion.
type EpisodeChunk struct {
	SeqIndex     int
	HeadingPath  string
	Content      string
	SearchTokens []string
}

// GroupIDForGame maps a canonical game slug into a FalkorDB-safe physical graph
// name (hyphens normalized to underscores, empty mapped to "global").
func GroupIDForGame(gameCode string) string {
	slug := strings.ToLower(strings.TrimSpace(gameCode))
	if slug == "" {
		return "global"
	}
	return strings.ReplaceAll(slug, "-", "_")
}

// StableDocumentID derives a deterministic document ID from a managed sourceKey.
func StableDocumentID(sourceKey string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(sourceKey)))
	return "doc-" + hex.EncodeToString(sum[:16])
}

// StableTrackID derives a deterministic track ID from a managed sourceKey.
func StableTrackID(sourceKey string) string {
	sum := sha256.Sum256([]byte("track:" + strings.TrimSpace(sourceKey)))
	return "trk-" + hex.EncodeToString(sum[:12])
}

// ParseEnvelope splits a XiaoLanHe-Knowledge-v1 envelope into metadata headers
// and body text.
func ParseEnvelope(envelope string) ParsedEnvelope {
	normalized := strings.ReplaceAll(envelope, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "XiaoLanHe-Knowledge-v1" {
		return ParsedEnvelope{Body: strings.TrimSpace(normalized)}
	}
	var out ParsedEnvelope
	bodyStart := 1
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			bodyStart = i + 1
			break
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			bodyStart = i
			break
		}
		val = strings.TrimSpace(val)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "title":
			out.Title = val
		case "source-type":
			out.SourceType = val
		case "game-code":
			out.GameCode = strings.ToLower(val)
		case "region-code":
			out.RegionCode = val
		case "patch-version":
			out.PatchVersion = val
		case "patch-time":
			if parsed, err := time.Parse(time.RFC3339, val); err == nil {
				utc := parsed.UTC()
				out.PatchTime = &utc
			}
		}
		bodyStart = i + 1
	}
	if bodyStart < len(lines) {
		out.Body = strings.TrimSpace(strings.Join(lines[bodyStart:], "\n"))
	}
	return out
}

// SplitMarkdownEpisodes splits a Markdown document into bounded semantic
// chapters on ## / ### heading boundaries while preserving parent heading
// breadcrumbs. Each output chunk maps 1:1 to one PG episode row and one
// Graphiti episode_uuid.
func SplitMarkdownEpisodes(title, body string, minRunes, maxRunes int) []EpisodeChunk {
	if minRunes <= 0 {
		minRunes = DefaultChunkMinRunes
	}
	if maxRunes <= minRunes {
		maxRunes = DefaultChunkMaxRunes
	}
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if body == "" {
		if strings.TrimSpace(title) == "" {
			return nil
		}
		body = strings.TrimSpace(title)
	}

	type rawSection struct {
		headingPath string
		text        string
	}
	lines := strings.Split(body, "\n")
	var (
		h1, h2, h3 string
		buf        []string
		sections   []rawSection
	)
	currentPath := func() string {
		parts := make([]string, 0, 4)
		if t := strings.TrimSpace(title); t != "" {
			parts = append(parts, t)
		}
		for _, h := range []string{h1, h2, h3} {
			if h != "" && (len(parts) == 0 || parts[len(parts)-1] != h) {
				parts = append(parts, h)
			}
		}
		return strings.Join(parts, " > ")
	}
	flush := func() {
		text := strings.TrimSpace(strings.Join(buf, "\n"))
		buf = nil
		if text == "" {
			return
		}
		sections = append(sections, rawSection{headingPath: currentPath(), text: text})
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "# "):
			flush()
			h1 = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			h2, h3 = "", ""
			buf = append(buf, line)
		case strings.HasPrefix(trimmed, "## "):
			flush()
			h2 = strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			h3 = ""
			buf = append(buf, line)
		case strings.HasPrefix(trimmed, "### "):
			flush()
			h3 = strings.TrimSpace(strings.TrimPrefix(trimmed, "### "))
			buf = append(buf, line)
		default:
			buf = append(buf, line)
		}
	}
	flush()

	// Merge consecutive tiny sections when they fit comfortably under minRunes,
	// and split oversized sections (> maxRunes) on paragraph/sentence boundaries.
	var chunks []EpisodeChunk
	var pendingPath string
	var pendingParts []string
	pendingLen := 0

	emit := func(headingPath, content string) {
		content = strings.TrimSpace(content)
		if content == "" {
			return
		}
		fullContent := content
		if headingPath != "" && !strings.HasPrefix(content, "【") {
			fullContent = "【" + headingPath + "】\n" + content
		}
		chunks = append(chunks, EpisodeChunk{
			SeqIndex:     len(chunks),
			HeadingPath:  truncateRunes(headingPath, 500),
			Content:      fullContent,
			SearchTokens: ExtractSearchTokens(fullContent, maxEpisodeTokens),
		})
	}

	flushPending := func() {
		if len(pendingParts) == 0 {
			return
		}
		emit(pendingPath, strings.Join(pendingParts, "\n\n"))
		pendingPath = ""
		pendingParts = nil
		pendingLen = 0
	}

	for _, sec := range sections {
		secLen := utf8.RuneCountInString(sec.text)
		if secLen > maxRunes {
			flushPending()
			for _, piece := range splitOversizedText(sec.text, maxRunes) {
				emit(sec.headingPath, piece)
			}
			continue
		}
		if pendingLen > 0 && pendingLen+secLen <= maxRunes && pendingLen < minRunes {
			pendingParts = append(pendingParts, sec.text)
			pendingLen += secLen
			continue
		}
		flushPending()
		pendingPath = sec.headingPath
		pendingParts = []string{sec.text}
		pendingLen = secLen
	}
	flushPending()
	return chunks
}

func splitOversizedText(text string, maxRunes int) []string {
	paragraphs := strings.Split(text, "\n\n")
	var pieces []string
	var cur []string
	curLen := 0

	flushCur := func() {
		if len(cur) == 0 {
			return
		}
		pieces = append(pieces, strings.TrimSpace(strings.Join(cur, "\n\n")))
		cur = nil
		curLen = 0
	}

	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		pLen := utf8.RuneCountInString(para)
		if pLen > maxRunes {
			flushCur()
			pieces = append(pieces, splitByLinesOrRunes(para, maxRunes)...)
			continue
		}
		if curLen > 0 && curLen+pLen+2 > maxRunes {
			flushCur()
		}
		cur = append(cur, para)
		curLen += pLen + 2
	}
	flushCur()
	return pieces
}

func splitByLinesOrRunes(text string, maxRunes int) []string {
	lines := strings.Split(text, "\n")
	var out []string
	var cur []string
	curLen := 0
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.TrimSpace(strings.Join(cur, "\n")))
			cur = nil
			curLen = 0
		}
	}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lLen := utf8.RuneCountInString(line)
		if lLen > maxRunes {
			flush()
			runes := []rune(line)
			for i := 0; i < len(runes); i += maxRunes {
				end := i + maxRunes
				if end > len(runes) {
					end = len(runes)
				}
				out = append(out, string(runes[i:end]))
			}
			continue
		}
		if curLen > 0 && curLen+lLen+1 > maxRunes {
			flush()
		}
		cur = append(cur, line)
		curLen += lLen + 1
	}
	flush()
	return out
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// ExtractSearchTokens produces deterministic CJK 2-gram + 3-gram tokens and
// lowercase ASCII/alphanumeric tokens (len >= 2) so PG GIN search matches both
// 2-character Chinese game terms ("中毒", "劈棍", "骨钉") and English/mixed terms
// ("sandevistan", "cyberdeck", "catalyst").
func ExtractSearchTokens(text string, maxTokens int) []string {
	if maxTokens <= 0 {
		maxTokens = maxEpisodeTokens
	}
	seen := make(map[string]struct{}, 64)
	out := make([]string, 0, 64)
	add := func(tok string) bool {
		if tok == "" {
			return false
		}
		if _, ok := seen[tok]; ok {
			return false
		}
		seen[tok] = struct{}{}
		out = append(out, tok)
		return len(out) >= maxTokens
	}

	var cjkRun []rune
	var asciiRun []rune

	flushCJK := func() bool {
		n := len(cjkRun)
		if n >= 2 {
			for i := 0; i <= n-2; i++ {
				if add(string(cjkRun[i : i+2])) {
					cjkRun = cjkRun[:0]
					return true
				}
			}
			for i := 0; i <= n-3; i++ {
				if add(string(cjkRun[i : i+3])) {
					cjkRun = cjkRun[:0]
					return true
				}
			}
		}
		cjkRun = cjkRun[:0]
		return false
	}

	flushASCII := func() bool {
		if len(asciiRun) >= 2 {
			if add(strings.ToLower(string(asciiRun))) {
				asciiRun = asciiRun[:0]
				return true
			}
		}
		asciiRun = asciiRun[:0]
		return false
	}

	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r):
			if flushASCII() {
				return out
			}
			cjkRun = append(cjkRun, r)
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			if flushCJK() {
				return out
			}
			asciiRun = append(asciiRun, r)
		default:
			if flushCJK() || flushASCII() {
				return out
			}
		}
	}
	_ = flushCJK()
	_ = flushASCII()
	return out
}

// ExtractRawQueryTerms extracts clean non-trivial terms from a query string for
// PG ILIKE exact-substring score boosting.
func ExtractRawQueryTerms(query string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if utf8.RuneCountInString(s) < 2 {
			return
		}
		key := strings.ToLower(s)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, s)
	}
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			add(string(cur))
			cur = cur[:0]
		}
	}
	for _, r := range query {
		if unicode.Is(unicode.Han, r) || unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur = append(cur, r)
		} else {
			flush()
		}
	}
	flush()
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

var historicalQueryKeywords = []string{
	"以前", "改版前", "改版之前", "旧版", "旧版本", "改动前",
	"削弱前", "加强前", "历史版本", "之前版本",
	"previous patch", "before nerf", "before buff", "before rework",
	"old version", "patch history", "used to",
}

// IsHistoricalQuery reports whether a user query asks about superseded or
// historical patch mechanics and should include invalidated temporal facts.
func IsHistoricalQuery(query string) bool {
	lower := strings.ToLower(strings.TrimSpace(query))
	if lower == "" {
		return false
	}
	for _, kw := range historicalQueryKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}
