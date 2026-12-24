package webfetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	adapterwebfetch "github.com/red060324/XiaoLanHe/internal/adapter/webfetch"
	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

const (
	defaultFetchTimeout    = 12 * time.Second
	defaultMaxBodyBytes    = int64(2 << 20) // 2 MiB
	defaultMaxContentRunes = 32_000
	defaultWikiUserAgent   = "XiaoLanHeKnowledgeBot/1.0 (+https://github.com/red060324/XiaoLanHe)"
)

// Fetcher implements knowledge usecase.URLFetcher with SSRF fail-closed
// validation, MediaWiki API-first structured cleaning, and ChainFetcher fallback.
type Fetcher struct {
	fallback        adapterwebfetch.Fetcher
	client          *http.Client
	resolver        adapterwebfetch.Resolver
	allowLoopback   bool
	timeout         time.Duration
	maxBodyBytes    int64
	maxContentRunes int
	userAgent       string
	// mediaWikiOverrideBase is used exclusively in unit tests to redirect MediaWiki
	// API calls to a local httptest.Server without external network calls.
	mediaWikiOverrideBase string
}

func NewFetcher(fallback adapterwebfetch.Fetcher) *Fetcher {
	return &Fetcher{
		fallback:        fallback,
		client:          adapterwebfetch.NewSafeHTTPClient(defaultFetchTimeout, nil, false),
		timeout:         defaultFetchTimeout,
		maxBodyBytes:    defaultMaxBodyBytes,
		maxContentRunes: defaultMaxContentRunes,
		userAgent:       defaultWikiUserAgent,
	}
}

func (f *Fetcher) FetchDraft(ctx context.Context, rawURL string) (entity.FetchedPage, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || len(rawURL) > 2048 {
		return entity.FetchedPage{}, entity.ErrInvalidInput
	}
	timeout := f.timeout
	if timeout <= 0 {
		timeout = defaultFetchTimeout
	}
	fetchCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	parsed, _, err := adapterwebfetch.ValidatePublicURL(fetchCtx, rawURL, f.resolver, f.allowLoopback)
	if err != nil {
		if errors.Is(err, adapterwebfetch.ErrBlockedURL) {
			return entity.FetchedPage{}, entity.ErrInvalidInput
		}
		return entity.FetchedPage{}, entity.ErrUnavailable
	}

	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	suggestedGame := SuggestGameCodeFromHost(host)

	if mwAPI, mwKind, ok := f.buildMediaWikiAPIURL(parsed); ok {
		if _, _, apiErr := adapterwebfetch.ValidatePublicURL(fetchCtx, mwAPI, f.resolver, f.allowLoopback); apiErr != nil {
			if errors.Is(apiErr, adapterwebfetch.ErrBlockedURL) {
				return entity.FetchedPage{}, entity.ErrInvalidInput
			}
			return entity.FetchedPage{}, entity.ErrUnavailable
		}
		page, mwErr := f.fetchMediaWiki(fetchCtx, mwAPI, mwKind, rawURL, suggestedGame)
		if mwErr == nil {
			return page, nil
		}
		if errors.Is(mwErr, entity.ErrInvalidInput) || errors.Is(mwErr, context.DeadlineExceeded) || errors.Is(mwErr, context.Canceled) {
			return entity.FetchedPage{}, mwErr
		}
		// Fall through to generic ChainFetcher if MediaWiki API returns non-fatal error.
	}

	if f.fallback == nil {
		return entity.FetchedPage{}, entity.ErrUnavailable
	}
	page, fbErr := f.fallback.Fetch(fetchCtx, rawURL)
	if fbErr != nil {
		if errors.Is(fbErr, adapterwebfetch.ErrBlockedURL) {
			return entity.FetchedPage{}, entity.ErrInvalidInput
		}
		if errors.Is(fbErr, context.DeadlineExceeded) || errors.Is(fbErr, context.Canceled) {
			return entity.FetchedPage{}, fbErr
		}
		return entity.FetchedPage{}, entity.ErrUnavailable
	}
	cleaned, truncated := truncateRunes(cleanPlainMarkdown(page.Markdown), f.effectiveMaxRunes())
	if cleaned == "" {
		return entity.FetchedPage{}, entity.ErrUnavailable
	}
	extractor := strings.TrimSpace(page.Provider)
	if extractor == "" {
		extractor = "webfetch"
	}
	return entity.FetchedPage{
		URL:               rawURL,
		Title:             strings.TrimSpace(page.Title),
		ContentText:       cleaned,
		SourceType:        "web_article",
		Extractor:         extractor,
		SuggestedGameCode: suggestedGame,
		Truncated:         truncated,
	}, nil
}

func (f *Fetcher) effectiveMaxRunes() int {
	if f.maxContentRunes > 0 {
		return f.maxContentRunes
	}
	return defaultMaxContentRunes
}

func (f *Fetcher) effectiveMaxBody() int64 {
	if f.maxBodyBytes > 0 {
		return f.maxBodyBytes
	}
	return defaultMaxBodyBytes
}

func (f *Fetcher) buildMediaWikiAPIURL(parsed *url.URL) (apiURL, kind string, ok bool) {
	if parsed == nil {
		return "", "", false
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	pathStr := parsed.Path
	if !strings.HasPrefix(pathStr, "/wiki/") {
		return "", "", false
	}
	pageRaw := strings.TrimPrefix(pathStr, "/wiki/")
	pageRaw = strings.TrimSpace(pageRaw)
	if pageRaw == "" {
		return "", "", false
	}
	if unescaped, err := url.PathUnescape(pageRaw); err == nil && strings.TrimSpace(unescaped) != "" {
		pageRaw = strings.TrimSpace(unescaped)
	}

	if f.mediaWikiOverrideBase != "" {
		q := url.Values{}
		q.Set("action", "parse")
		q.Set("page", pageRaw)
		q.Set("prop", "text|displaytitle")
		q.Set("disableeditsection", "1")
		q.Set("redirects", "1")
		q.Set("format", "json")
		return strings.TrimRight(f.mediaWikiOverrideBase, "/") + "/api.php?" + q.Encode(), "parse", true
	}

	switch {
	case host == "zh.wikipedia.org":
		q := url.Values{}
		q.Set("action", "query")
		q.Set("prop", "extracts")
		q.Set("explaintext", "1")
		q.Set("redirects", "1")
		q.Set("titles", pageRaw)
		q.Set("format", "json")
		return "https://zh.wikipedia.org/w/api.php?" + q.Encode(), "wikipedia_extract", true
	case host == "bg3.wiki":
		q := url.Values{}
		q.Set("action", "parse")
		q.Set("page", pageRaw)
		q.Set("prop", "text|displaytitle")
		q.Set("disableeditsection", "1")
		q.Set("redirects", "1")
		q.Set("format", "json")
		return "https://bg3.wiki/w/api.php?" + q.Encode(), "parse", true
	case strings.HasSuffix(host, ".wiki.gg") || strings.HasSuffix(host, ".fandom.com"):
		q := url.Values{}
		q.Set("action", "parse")
		q.Set("page", pageRaw)
		q.Set("prop", "text|displaytitle")
		q.Set("disableeditsection", "1")
		q.Set("redirects", "1")
		q.Set("format", "json")
		return "https://" + host + "/api.php?" + q.Encode(), "parse", true
	default:
		return "", "", false
	}
}

func (f *Fetcher) fetchMediaWiki(ctx context.Context, apiURL, kind, origURL, suggestedGame string) (entity.FetchedPage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return entity.FetchedPage{}, entity.ErrInvalidInput
	}
	ua := f.userAgent
	if ua == "" {
		ua = defaultWikiUserAgent
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/json")

	client := f.client
	if client == nil {
		client = adapterwebfetch.NewSafeHTTPClient(defaultFetchTimeout, f.resolver, f.allowLoopback)
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, adapterwebfetch.ErrBlockedURL) {
			return entity.FetchedPage{}, entity.ErrInvalidInput
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return entity.FetchedPage{}, err
		}
		return entity.FetchedPage{}, entity.ErrUnavailable
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return entity.FetchedPage{}, entity.ErrUnavailable
	}
	maxBody := f.effectiveMaxBody()
	rawBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if readErr != nil {
		if errors.Is(readErr, context.DeadlineExceeded) || errors.Is(readErr, context.Canceled) {
			return entity.FetchedPage{}, readErr
		}
		return entity.FetchedPage{}, entity.ErrUnavailable
	}
	if int64(len(rawBytes)) > maxBody {
		return entity.FetchedPage{}, entity.ErrInvalidInput
	}

	var title, content string
	if kind == "wikipedia_extract" {
		var payload struct {
			Query struct {
				Pages map[string]struct {
					Title   string `json:"title"`
					Extract string `json:"extract"`
				} `json:"pages"`
			} `json:"query"`
		}
		if err := json.Unmarshal(rawBytes, &payload); err != nil {
			return entity.FetchedPage{}, entity.ErrUnavailable
		}
		for pid, p := range payload.Query.Pages {
			if pid == "-1" {
				continue
			}
			title = strings.TrimSpace(p.Title)
			content = cleanPlainMarkdown(p.Extract)
			break
		}
	} else {
		var payload struct {
			Parse *struct {
				Title        string            `json:"title"`
				DisplayTitle string            `json:"displaytitle"`
				Text         map[string]string `json:"text"`
			} `json:"parse"`
		}
		if err := json.Unmarshal(rawBytes, &payload); err != nil || payload.Parse == nil {
			return entity.FetchedPage{}, entity.ErrUnavailable
		}
		title = stripTags(payload.Parse.DisplayTitle)
		if title == "" {
			title = strings.TrimSpace(payload.Parse.Title)
		}
		content = CleanMediaWikiHTML(payload.Parse.Text["*"])
	}

	cleaned, truncated := truncateRunes(content, f.effectiveMaxRunes())
	if cleaned == "" {
		return entity.FetchedPage{}, entity.ErrUnavailable
	}
	return entity.FetchedPage{
		URL:               origURL,
		Title:             title,
		ContentText:       cleaned,
		SourceType:        "wiki_guide",
		Extractor:         "mediawiki_api",
		SuggestedGameCode: suggestedGame,
		Truncated:         truncated,
	}, nil
}

// SuggestGameCodeFromHost maps well-known game wiki hosts to canonical game slugs.
func SuggestGameCodeFromHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	switch host {
	case "bg3.wiki":
		return "baldurs-gate-3"
	case "eldenring.wiki.gg":
		return "elden-ring"
	case "blackmythwukong.fandom.com":
		return "black-myth-wukong"
	case "cyberpunk.fandom.com":
		return "cyberpunk-2077"
	case "hollowknight.fandom.com":
		return "hollow-knight"
	case "hades.wiki.gg", "hades.fandom.com":
		return "hades"
	case "slay-the-spire.fandom.com":
		return "slay-the-spire"
	case "apexlegends.wiki.gg":
		return "apex-legends"
	default:
		return ""
	}
}

var (
	reStripScriptStyle = regexp.MustCompile(`(?is)<(?:script|style|noscript|aside|nav|footer)[^>]*>.*?</(?:script|style|noscript|aside|nav|footer)>`)
	reStripComments    = regexp.MustCompile(`(?s)<!--.*?-->`)
	reStripInfoboxTbl  = regexp.MustCompile(`(?is)<table[^>]*class="[^"]*(?:infobox|navbox|metadata|ambox|mbox|toc|wikitable-nav)[^"]*"[^>]*>.*?</table>`)
	reStripNoiseDiv    = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*(?:toc|navbox|reflist|references|mw-references-wrap|portable-infobox|printfooter|catlinks|mw-editsection)[^"]*"[^>]*>.*?</div>`)
	reStripSup         = regexp.MustCompile(`(?is)<sup[^>]*>.*?</sup>`)
	reHeading          = regexp.MustCompile(`(?is)<h([2-4])[^>]*>(.*?)</h[2-4]>`)
	reListItem         = regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`)
	reParagraph        = regexp.MustCompile(`(?is)<p[^>]*>(.*?)</p>`)
	reTableRow         = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
	reTableCell        = regexp.MustCompile(`(?is)<t[hd][^>]*>(.*?)</t[hd]>`)
	reHTMLTag          = regexp.MustCompile(`(?s)<[^>]+>`)
	reMultiSpace       = regexp.MustCompile(`[ \t]+`)
	reMultiNewline     = regexp.MustCompile(`\n{3,}`)
)

// CleanMediaWikiHTML strips MediaWiki chrome (infoboxes, navboxes, references,
// TOCs, edit buttons, scripts) and converts headings, lists, tables, and
// paragraphs into clean section-structured Markdown.
func CleanMediaWikiHTML(rawHTML string) string {
	s := reStripComments.ReplaceAllString(rawHTML, " ")
	s = reStripScriptStyle.ReplaceAllString(s, " ")
	// Strip nested infobox/navbox/noise blocks (2 passes handle shallow nesting).
	for i := 0; i < 2; i++ {
		s = reStripInfoboxTbl.ReplaceAllString(s, " ")
		s = reStripNoiseDiv.ReplaceAllString(s, " ")
	}
	s = reStripSup.ReplaceAllString(s, "")

	s = reHeading.ReplaceAllStringFunc(s, func(match string) string {
		sub := reHeading.FindStringSubmatch(match)
		if len(sub) != 3 {
			return "\n"
		}
		text := stripTags(sub[2])
		text = strings.TrimSuffix(strings.TrimSpace(text), "[edit]")
		text = strings.TrimSpace(text)
		if text == "" || isNoiseHeading(text) {
			return "\n"
		}
		prefix := "## "
		if sub[1] == "3" {
			prefix = "### "
		} else if sub[1] == "4" {
			prefix = "#### "
		}
		return "\n\n" + prefix + text + "\n"
	})

	s = reTableRow.ReplaceAllStringFunc(s, func(match string) string {
		cells := reTableCell.FindAllStringSubmatch(match, -1)
		if len(cells) == 0 {
			return "\n"
		}
		parts := make([]string, 0, len(cells))
		for _, c := range cells {
			if txt := stripTags(c[1]); txt != "" {
				parts = append(parts, txt)
			}
		}
		if len(parts) == 0 {
			return "\n"
		}
		return "\n- " + strings.Join(parts, " | ")
	})

	s = reListItem.ReplaceAllStringFunc(s, func(match string) string {
		sub := reListItem.FindStringSubmatch(match)
		if len(sub) != 2 {
			return "\n"
		}
		text := stripTags(sub[1])
		if text == "" {
			return "\n"
		}
		return "\n- " + text
	})

	s = reParagraph.ReplaceAllStringFunc(s, func(match string) string {
		sub := reParagraph.FindStringSubmatch(match)
		if len(sub) != 2 {
			return "\n"
		}
		text := stripTags(sub[1])
		if text == "" {
			return "\n"
		}
		return "\n" + text + "\n"
	})

	s = reHTMLTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return cleanPlainMarkdown(s)
}

func isNoiseHeading(h string) bool {
	lower := strings.ToLower(strings.TrimSpace(h))
	switch lower {
	case "references", "external links", "see also", "gallery", "navigation", "trivia", "notes and references", "外部链接", "参考资料", "参见", "注释":
		return true
	default:
		return false
	}
}

func stripTags(raw string) string {
	s := reHTMLTag.ReplaceAllString(raw, " ")
	s = html.UnescapeString(s)
	s = reMultiSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func cleanPlainMarkdown(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = reMultiSpace.ReplaceAllString(strings.TrimSpace(line), " ")
		if line == "" {
			out = append(out, "")
			continue
		}
		lower := strings.ToLower(line)
		if lower == "jump to navigation" || lower == "jump to search" || lower == "ad placeholder" {
			continue
		}
		out = append(out, line)
	}
	joined := strings.Join(out, "\n")
	joined = reMultiNewline.ReplaceAllString(joined, "\n\n")
	return strings.TrimSpace(joined)
}

func truncateRunes(s string, maxRunes int) (string, bool) {
	trimmed := strings.TrimSpace(s)
	if maxRunes <= 0 || utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed, false
	}
	runes := []rune(trimmed)
	cut := strings.TrimSpace(string(runes[:maxRunes]))
	// Prefer breaking cleanly at a paragraph or newline boundary within the last 10%.
	if idx := strings.LastIndex(cut, "\n\n"); idx > len(cut)*8/10 {
		cut = strings.TrimSpace(cut[:idx])
	} else if idx := strings.LastIndex(cut, "\n"); idx > len(cut)*9/10 {
		cut = strings.TrimSpace(cut[:idx])
	}
	return fmt.Sprintf("%s", cut), true
}
