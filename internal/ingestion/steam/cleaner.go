package steam

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const bbAttrPattern = `(?:=(?:"[^"]*"|'[^']*'|[^\s\]]+)|(?:\s+[a-z][a-z0-9_-]*=(?:"[^"]*"|'[^']*'|[^\s\]]+))+)`

var (
	reScriptStyle      = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	reHTMLHeading      = regexp.MustCompile(`(?is)<h([1-6])[^>]*>(.*?)</h[1-6]>`)
	reHTMLListItem     = regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`)
	reHTMLBlock        = regexp.MustCompile(`(?is)</?(p|div|section|article|tr|table|ul|ol|blockquote|hr)[^>]*>`)
	reHTMLBreak        = regexp.MustCompile(`(?is)<br\s*/?>`)
	reHTMLTag          = regexp.MustCompile(`(?is)<[^>]+>`)
	reSteamClanToken   = regexp.MustCompile(`\{STEAM_CLAN_(?:LOC_)?IMAGE\}(?:/[^\s\]"'<>]+)?`)
	reBBImgPair        = regexp.MustCompile(`(?is)\[img(?:` + bbAttrPattern + `)?\s*\].*?\[/img\]`)
	reBBPreviewYTPair  = regexp.MustCompile(`(?is)\[previewyoutube(?:` + bbAttrPattern + `)?\s*\].*?\[/previewyoutube\]`)
	reBBVideoPair      = regexp.MustCompile(`(?is)\[video(?:` + bbAttrPattern + `)?\s*\].*?\[/video\]`)
	reBBContainerOpen  = regexp.MustCompile(`(?i)\[(?:expand|carousel|dynamiclink|doclink|og)(?:` + bbAttrPattern + `)?\s*/?\]`)
	reBBContainerClose = regexp.MustCompile(`(?i)\[/(?:expand|carousel|dynamiclink|doclink|og)\]`)
	reBBURLWithText    = regexp.MustCompile(`(?is)\[url=([^\]]+)\](.*?)\[/url\]`)
	reBBURLPlain       = regexp.MustCompile(`(?is)\[url\](.*?)\[/url\]`)
	reBBHeading1       = regexp.MustCompile(`(?is)\[h1\](.*?)\[/h1\]`)
	reBBHeading2       = regexp.MustCompile(`(?is)\[h2\](.*?)\[/h2\]`)
	reBBHeading3       = regexp.MustCompile(`(?is)\[h3\](.*?)\[/h3\]`)
	reBBItem           = regexp.MustCompile(`(?i)\[\*\]`)
	reBBBreak          = regexp.MustCompile(`(?i)\[/?br\s*/?\]`)
	reBBHRPair         = regexp.MustCompile(`(?i)\[hr\s*/?\](?:\s*\[/hr\])?`)
	reBBHRClose        = regexp.MustCompile(`(?i)\[/hr\]`)
	reBBQuote          = regexp.MustCompile(`(?i)\[/?quote(?:` + bbAttrPattern + `)?\s*\]`)
	reBBBlockList      = regexp.MustCompile(`(?i)\[/?(?:list|olist|table|tr)(?:` + bbAttrPattern + `)?\s*\]`)
	reBBKnownOpenTag   = regexp.MustCompile(`(?i)\[(?:strike|spoiler|noparse|code|quote|list|olist|url|img|h[1-6]|br|hr|table|tr|th|td|previewyoutube|video|carousel|dynamiclink|expand|doclink|og|\*)(?:` + bbAttrPattern + `)?\s*/?\]`)
	reBBKnownCloseTag  = regexp.MustCompile(`(?i)\[/(?:strike|spoiler|noparse|code|quote|list|olist|url|img|h[1-6]|br|hr|table|tr|th|td|previewyoutube|video|carousel|dynamiclink|expand|doclink|og|\*)\]`)
	reMultiBlank       = regexp.MustCompile(`\n{3,}`)
	reSpaceRun         = regexp.MustCompile(`[ \t\f\v]+`)
	reChineseDate      = regexp.MustCompile(`(\d{4})\s*年\s*(\d{1,2})\s*月(?:\s*(\d{1,2})\s*日)?`)
	rePatchVersion     = regexp.MustCompile(`(?i)\b(?:v|ver\.?\s*|version\s+|patch\s+|update\s+|版本\s*)?(\d+\.\d+(?:\.\d+){0,2}[a-z]?)\b`)
)

// CleanMarkup converts Steam Store HTML and Steam News BBCode into clean,
// human-readable Markdown suitable for PostgreSQL descriptions, knowledge
// drafts, and community posts while preserving in-game key hints like [T],
// [W][A][S][D], [P] and natural bracketed text like [i want a refund].
func CleanMarkup(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = reScriptStyle.ReplaceAllString(s, "")

	// 1. Strip Steam clan image placeholder tokens before and around media cleanup.
	s = reSteamClanToken.ReplaceAllString(s, "")

	// 2. Strip pure media tags together with their embedded media payloads.
	s = reBBImgPair.ReplaceAllString(s, "")
	s = reBBPreviewYTPair.ReplaceAllString(s, "")
	s = reBBVideoPair.ReplaceAllString(s, "")

	// 3. Strip container tag shells while preserving inner text (e.g. [expand] notes).
	s = reBBContainerOpen.ReplaceAllString(s, "\n\n")
	s = reBBContainerClose.ReplaceAllString(s, "\n\n")

	// 4. Headings (HTML & BBCode).
	s = reHTMLHeading.ReplaceAllStringFunc(s, func(match string) string {
		sub := reHTMLHeading.FindStringSubmatch(match)
		if len(sub) != 3 {
			return match
		}
		return "\n\n### " + strings.TrimSpace(sub[2]) + "\n"
	})
	for _, reH := range []*regexp.Regexp{reBBHeading1, reBBHeading2, reBBHeading3} {
		s = reH.ReplaceAllStringFunc(s, func(match string) string {
			sub := reH.FindStringSubmatch(match)
			if len(sub) != 2 {
				return match
			}
			return "\n\n### " + strings.TrimSpace(sub[1]) + "\n"
		})
	}

	// 5. URL BBCode tags (strip wrapping quotes around URL).
	s = reBBURLWithText.ReplaceAllStringFunc(s, func(match string) string {
		sub := reBBURLWithText.FindStringSubmatch(match)
		if len(sub) != 3 {
			return match
		}
		rawURL := stripWrappingQuotes(strings.TrimSpace(sub[1]))
		label := strings.TrimSpace(sub[2])
		if rawURL == "" {
			return label
		}
		if label == "" || label == rawURL {
			return rawURL
		}
		return label + " (" + rawURL + ")"
	})
	s = reBBURLPlain.ReplaceAllStringFunc(s, func(match string) string {
		sub := reBBURLPlain.FindStringSubmatch(match)
		if len(sub) != 2 {
			return match
		}
		return stripWrappingQuotes(strings.TrimSpace(sub[1]))
	})

	// 6. Block-level BBCode & HTML conversions.
	s = reHTMLListItem.ReplaceAllString(s, "\n- $1")
	s = reBBItem.ReplaceAllString(s, "\n- ")
	s = replacePairedSingleLetterBBCode(s, 'p', "\n\n", "\n\n")
	s = reBBBreak.ReplaceAllString(s, "\n")
	s = reBBHRPair.ReplaceAllString(s, "\n\n---\n\n")
	s = reBBHRClose.ReplaceAllString(s, "\n\n")
	s = reBBQuote.ReplaceAllString(s, "\n\n")
	s = reBBBlockList.ReplaceAllString(s, "\n")
	s = reHTMLBreak.ReplaceAllString(s, "\n")
	s = reHTMLBlock.ReplaceAllString(s, "\n\n")
	s = reHTMLTag.ReplaceAllString(s, " ")

	// 7. Paired single-letter inline format tags only (isolated [W][A][S][D]/[I]/[B]/[U]/[P]/[T] stay intact).
	for _, letter := range []byte{'b', 'i', 'u', 's'} {
		s = replacePairedSingleLetterBBCode(s, letter, "", "")
	}

	// 8. Whitelisted multi-letter BBCode tag cleanup with strict attribute grammar.
	s = reBBKnownOpenTag.ReplaceAllString(s, "")
	s = reBBKnownCloseTag.ReplaceAllString(s, "")
	s = reSteamClanToken.ReplaceAllString(s, "")

	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")

	lines := strings.Split(s, "\n")
	cleanedLines := make([]string, 0, len(lines))
	for _, line := range lines {
		line = sanitizeLine(line)
		line = strings.TrimSpace(reSpaceRun.ReplaceAllString(line, " "))
		cleanedLines = append(cleanedLines, line)
	}
	out := strings.Join(cleanedLines, "\n")
	out = reMultiBlank.ReplaceAllString(out, "\n\n")
	return strings.TrimSpace(out)
}

func stripWrappingQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return strings.TrimSpace(s[1 : len(s)-1])
		}
	}
	return s
}

// replacePairedSingleLetterBBCode strips/replaces strictly matched same-case
// opening and closing single-letter BBCode tags (e.g. [p]...[/p], [b]...[/b])
// in linear time without touching isolated key prompts such as [P], [I], [B],
// [U], [S], [T], or [W][A][S][D].
func replacePairedSingleLetterBBCode(s string, lowerLetter byte, openRepl, closeRepl string) string {
	upperLetter := lowerLetter - 'a' + 'A'
	s = replaceExactCasePairedTag(s, lowerLetter, openRepl, closeRepl)
	s = replaceExactCasePairedTag(s, upperLetter, openRepl, closeRepl)
	return s
}

func replaceExactCasePairedTag(s string, letter byte, openRepl, closeRepl string) string {
	openTag := "[" + string(letter) + "]"
	closeTag := "[/" + string(letter) + "]"
	if !strings.Contains(s, openTag) || !strings.Contains(s, closeTag) {
		return s
	}

	type span struct {
		start int
		end   int
		repl  string
	}
	var openStack []int
	var replacements []span

	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], openTag) {
			openStack = append(openStack, i)
			i += len(openTag)
			continue
		}
		if strings.HasPrefix(s[i:], closeTag) {
			if len(openStack) > 0 {
				openPos := openStack[len(openStack)-1]
				openStack = openStack[:len(openStack)-1]
				replacements = append(replacements,
					span{start: openPos, end: openPos + len(openTag), repl: openRepl},
					span{start: i, end: i + len(closeTag), repl: closeRepl},
				)
			}
			i += len(closeTag)
			continue
		}
		i++
	}
	if len(replacements) == 0 {
		return s
	}

	// Sort spans by start ascending (simple insertion sort on small slice or index sort).
	for i := 1; i < len(replacements); i++ {
		cur := replacements[i]
		j := i - 1
		for j >= 0 && replacements[j].start > cur.start {
			replacements[j+1] = replacements[j]
			j--
		}
		replacements[j+1] = cur
	}

	var b strings.Builder
	b.Grow(len(s))
	pos := 0
	for _, sp := range replacements {
		if sp.start < pos {
			continue
		}
		b.WriteString(s[pos:sp.start])
		b.WriteString(sp.repl)
		pos = sp.end
	}
	b.WriteString(s[pos:])
	return b.String()
}

// SanitizeSingleLine strips control characters and newlines for header-safe fields.
func SanitizeSingleLine(raw string, maxRunes int) string {
	var b strings.Builder
	for _, r := range raw {
		if r == '\r' || r == '\n' || r == '\t' {
			b.WriteRune(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(reSpaceRun.ReplaceAllString(b.String(), " "))
	return TruncateRunes(cleaned, maxRunes)
}

func sanitizeLine(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r == '\t' {
			b.WriteRune(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func TruncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:maxRunes]))
}

// ParseReleaseDate parses common Chinese and English Steam release date strings.
func ParseReleaseDate(raw string) *time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if m := reChineseDate.FindStringSubmatch(s); len(m) == 4 {
		year, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		day := 1
		if m[3] != "" {
			day, _ = strconv.Atoi(m[3])
		}
		if year >= 1970 && month >= 1 && month <= 12 && day >= 1 && day <= 31 {
			t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
			return &t
		}
	}
	layouts := []string{
		"Jan 2, 2006",
		"2 Jan, 2006",
		"January 2, 2006",
		"2 January, 2006",
		"2006-01-02",
		"2006/01/02",
		"Jan 2006",
		"January 2006",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			utc := time.Date(t.Year(), t.Month(), max(1, t.Day()), 0, 0, 0, 0, time.UTC)
			return &utc
		}
	}
	return nil
}

// ExtractPatchVersion extracts a likely semantic version tag from an announcement title.
func ExtractPatchVersion(title string) string {
	m := rePatchVersion.FindStringSubmatch(title)
	if len(m) < 2 {
		return ""
	}
	v := strings.TrimSpace(m[1])
	// Reject bare 4-digit years like 2026.12 if unlikely, keep standard versions.
	if strings.HasPrefix(v, "202") && len(v) <= 7 {
		return ""
	}
	return SanitizeSingleLine(fmt.Sprintf("v%s", strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")), 64)
}
