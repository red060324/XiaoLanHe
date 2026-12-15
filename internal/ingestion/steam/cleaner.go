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

var (
	reScriptStyle   = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	reHTMLHeading   = regexp.MustCompile(`(?is)<h([1-6])[^>]*>(.*?)</h[1-6]>`)
	reHTMLListItem  = regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`)
	reHTMLBlock     = regexp.MustCompile(`(?is)</?(p|div|section|article|tr|table|ul|ol|blockquote|hr)[^>]*>`)
	reHTMLBreak     = regexp.MustCompile(`(?is)<br\s*/?>`)
	reHTMLTag       = regexp.MustCompile(`(?is)<[^>]+>`)
	reBBImage       = regexp.MustCompile(`(?is)\[(img|previewyoutube|video)[^\]]*\].*?\[/(img|previewyoutube|video)\]`)
	reBBURLWithText = regexp.MustCompile(`(?is)\[url=([^\]]+)\](.*?)\[/url\]`)
	reBBURLPlain    = regexp.MustCompile(`(?is)\[url\](.*?)\[/url\]`)
	reBBHeading     = regexp.MustCompile(`(?is)\[h([1-3])\](.*?)\[/h[1-3]\]`)
	reBBItem        = regexp.MustCompile(`(?i)\[\*\]`)
	reBBTag         = regexp.MustCompile(`(?is)\[/?[a-z0-9_=-]+(?:\s+[^\]]*)?\]`)
	reMultiBlank    = regexp.MustCompile(`\n{3,}`)
	reSpaceRun      = regexp.MustCompile(`[ \t\f\v]+`)
	reChineseDate   = regexp.MustCompile(`(\d{4})\s*年\s*(\d{1,2})\s*月(?:\s*(\d{1,2})\s*日)?`)
	rePatchVersion  = regexp.MustCompile(`(?i)\b(?:v|ver\.?\s*|version\s+|patch\s+|update\s+|版本\s*)?(\d+\.\d+(?:\.\d+){0,2}[a-z]?)\b`)
)

// CleanMarkup converts Steam Store HTML and Steam News BBCode into clean,
// human-readable Markdown suitable for PostgreSQL descriptions and LightRAG chunks.
func CleanMarkup(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = reScriptStyle.ReplaceAllString(s, "")
	s = reBBImage.ReplaceAllString(s, "")

	s = reHTMLHeading.ReplaceAllStringFunc(s, func(match string) string {
		sub := reHTMLHeading.FindStringSubmatch(match)
		if len(sub) != 3 {
			return match
		}
		return "\n\n### " + strings.TrimSpace(sub[2]) + "\n"
	})
	s = reBBHeading.ReplaceAllStringFunc(s, func(match string) string {
		sub := reBBHeading.FindStringSubmatch(match)
		if len(sub) != 3 {
			return match
		}
		return "\n\n### " + strings.TrimSpace(sub[2]) + "\n"
	})
	s = reBBURLWithText.ReplaceAllString(s, "$2 ($1)")
	s = reBBURLPlain.ReplaceAllString(s, "$1")
	s = reHTMLListItem.ReplaceAllString(s, "\n- $1")
	s = reBBItem.ReplaceAllString(s, "\n- ")
	s = reHTMLBreak.ReplaceAllString(s, "\n")
	s = reHTMLBlock.ReplaceAllString(s, "\n\n")
	s = reHTMLTag.ReplaceAllString(s, " ")
	s = reBBTag.ReplaceAllString(s, "")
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
