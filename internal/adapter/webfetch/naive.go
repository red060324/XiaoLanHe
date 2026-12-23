package webfetch

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

const (
	naiveProviderName    = "naive"
	maxHTMLDownloadBytes = 4 << 20 // 4 MiB raw HTML cap
)

type NaiveConfig struct {
	Timeout              time.Duration
	MinValidChars        int
	Resolver             Resolver
	AllowLoopbackForTest bool
}

type NaiveFetcher struct {
	minValidChars        int
	resolver             Resolver
	allowLoopbackForTest bool
	client               *http.Client
}

func NewNaiveFetcher(cfg NaiveConfig) *NaiveFetcher {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	minChars := cfg.MinValidChars
	if minChars <= 0 {
		minChars = 250
	}
	return &NaiveFetcher{
		minValidChars:        minChars,
		resolver:             cfg.Resolver,
		allowLoopbackForTest: cfg.AllowLoopbackForTest,
		client:               NewSafeHTTPClient(timeout, cfg.Resolver, cfg.AllowLoopbackForTest),
	}
}

func (n *NaiveFetcher) Fetch(ctx context.Context, targetURL string) (PageContent, error) {
	parsed, _, err := ValidatePublicURL(ctx, targetURL, n.resolver, n.allowLoopbackForTest)
	if err != nil {
		return PageContent{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return PageContent{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,text/markdown,text/plain;q=0.8,*/*;q=0.5")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,zh-CN;q=0.8,zh;q=0.7")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Upgrade-Insecure-Requests", "1")

	resp, err := n.client.Do(req)
	if err != nil {
		platformmetrics.Default().RecordWebFetch(naiveProviderName, "error")
		return PageContent{}, fmt.Errorf("%w: %v", ErrFetchUnavailable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		platformmetrics.Default().RecordWebFetch(naiveProviderName, "error")
		return PageContent{}, fmt.Errorf("%w: HTTP %d", ErrFetchUnavailable, resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxHTMLDownloadBytes))
	if err != nil {
		platformmetrics.Default().RecordWebFetch(naiveProviderName, "error")
		return PageContent{}, fmt.Errorf("%w: %v", ErrFetchUnavailable, err)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	var title, markdown string
	if strings.Contains(contentType, "text/markdown") || strings.Contains(contentType, "text/plain") {
		markdown = normalizeMarkdownWhitespace(string(raw))
	} else {
		title, markdown = ExtractReadableMarkdown(string(raw))
	}

	if isAntiBotOrJSShell(title, markdown) || utf8.RuneCountInString(markdown) < n.minValidChars {
		platformmetrics.Default().RecordWebFetch(naiveProviderName, "empty_shell")
		return PageContent{}, ErrInsufficientContent
	}

	platformmetrics.Default().RecordWebFetch(naiveProviderName, "ok")
	return PageContent{
		URL:      parsed.String(),
		Title:    title,
		Markdown: markdown,
		Provider: naiveProviderName,
	}, nil
}

var (
	reHTMLComments = regexp.MustCompile(`(?s)<!--.*?-->`)
	reDropBlocks   = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`),
		regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`),
		regexp.MustCompile(`(?is)<noscript\b[^>]*>.*?</noscript>`),
		regexp.MustCompile(`(?is)<svg\b[^>]*>.*?</svg>`),
		regexp.MustCompile(`(?is)<iframe\b[^>]*>.*?</iframe>`),
		regexp.MustCompile(`(?is)<nav\b[^>]*>.*?</nav>`),
		regexp.MustCompile(`(?is)<header\b[^>]*>.*?</header>`),
		regexp.MustCompile(`(?is)<footer\b[^>]*>.*?</footer>`),
		regexp.MustCompile(`(?is)<aside\b[^>]*>.*?</aside>`),
		regexp.MustCompile(`(?is)<form\b[^>]*>.*?</form>`),
	}
	reTitleTag   = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)
	reArticleTag = regexp.MustCompile(`(?is)<article\b[^>]*>(.*?)</article>`)
	reMainTag    = regexp.MustCompile(`(?is)<main\b[^>]*>(.*?)</main>`)
	reBodyTag    = regexp.MustCompile(`(?is)<body\b[^>]*>(.*?)</body>`)
	reTableBlock = regexp.MustCompile(`(?is)<table\b[^>]*>(.*?)</table>`)
	reRowBlock   = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	reCellBlock  = regexp.MustCompile(`(?is)<t[hd]\b[^>]*>(.*?)</t[hd]>`)
	rePreBlock   = regexp.MustCompile(`(?is)<pre\b[^>]*>(.*?)</pre>`)
	reHeading    = regexp.MustCompile(`(?is)<h([1-6])\b[^>]*>(.*?)</h[1-6]>`)
	reListItem   = regexp.MustCompile(`(?is)<li\b[^>]*>(.*?)</li>`)
	reBrTag      = regexp.MustCompile(`(?i)<br\s*/?>`)
	reBlockEnd   = regexp.MustCompile(`(?i)</(p|div|section|article|blockquote|ul|ol|dl|dt|dd)>`)
	reInlineCode = regexp.MustCompile(`(?is)<code\b[^>]*>(.*?)</code>`)
	reAnyTag     = regexp.MustCompile(`(?s)<[^>]+>`)
	reMultiBlank = regexp.MustCompile(`\n{3,}`)
	reSpaceRun   = regexp.MustCompile(`[ \t]+`)
)

func ExtractReadableMarkdown(rawHTML string) (string, string) {
	title := ""
	if m := reTitleTag.FindStringSubmatch(rawHTML); len(m) == 2 {
		title = cleanInlineText(m[1])
	}

	cleaned := reHTMLComments.ReplaceAllString(rawHTML, "")
	for _, rx := range reDropBlocks {
		cleaned = rx.ReplaceAllString(cleaned, "\n")
	}

	// Isolate primary article container when substantial; fall back to <main>, then <body>.
	focus := ""
	if matches := reArticleTag.FindAllStringSubmatch(cleaned, -1); len(matches) > 0 {
		var parts []string
		for _, m := range matches {
			parts = append(parts, m[1])
		}
		candidate := strings.Join(parts, "\n\n")
		if utf8.RuneCountInString(cleanInlineText(candidate)) >= 180 {
			focus = candidate
		}
	}
	if focus == "" {
		if m := reMainTag.FindStringSubmatch(cleaned); len(m) == 2 && utf8.RuneCountInString(cleanInlineText(m[1])) >= 180 {
			focus = m[1]
		}
	}
	if focus == "" {
		if m := reBodyTag.FindStringSubmatch(cleaned); len(m) == 2 {
			focus = m[1]
		} else {
			focus = cleaned
		}
	}

	// Convert HTML tables to Markdown tables first so table structure stays intact.
	focus = reTableBlock.ReplaceAllStringFunc(focus, func(tbl string) string {
		return "\n\n" + convertHTMLTableToMarkdown(tbl) + "\n\n"
	})

	// Convert <pre> blocks to fenced Markdown code blocks.
	focus = rePreBlock.ReplaceAllStringFunc(focus, func(pre string) string {
		inner := rePreBlock.FindStringSubmatch(pre)
		if len(inner) < 2 {
			return ""
		}
		codeText := html.UnescapeString(reAnyTag.ReplaceAllString(inner[1], ""))
		return "\n\n```\n" + strings.TrimSpace(codeText) + "\n```\n\n"
	})

	// Convert headings <h1>..<h6>.
	focus = reHeading.ReplaceAllStringFunc(focus, func(h string) string {
		sub := reHeading.FindStringSubmatch(h)
		if len(sub) != 3 {
			return h
		}
		level := int(sub[1][0] - '0')
		text := cleanInlineText(sub[2])
		if text == "" {
			return ""
		}
		if title == "" && level == 1 {
			title = text
		}
		return "\n\n" + strings.Repeat("#", level) + " " + text + "\n\n"
	})

	// Convert inline code and list items.
	focus = reInlineCode.ReplaceAllStringFunc(focus, func(c string) string {
		sub := reInlineCode.FindStringSubmatch(c)
		if len(sub) != 2 {
			return c
		}
		txt := cleanInlineText(sub[1])
		if txt == "" {
			return ""
		}
		return "`" + txt + "`"
	})
	focus = reListItem.ReplaceAllStringFunc(focus, func(li string) string {
		sub := reListItem.FindStringSubmatch(li)
		if len(sub) != 2 {
			return li
		}
		txt := cleanInlineText(sub[1])
		if txt == "" {
			return ""
		}
		return "\n- " + txt
	})

	focus = reBrTag.ReplaceAllString(focus, "\n")
	focus = reBlockEnd.ReplaceAllString(focus, "\n\n")
	focus = reAnyTag.ReplaceAllString(focus, "")
	focus = html.UnescapeString(focus)

	return title, normalizeMarkdownWhitespace(focus)
}

func convertHTMLTableToMarkdown(tblHTML string) string {
	rowMatches := reRowBlock.FindAllStringSubmatch(tblHTML, -1)
	if len(rowMatches) == 0 {
		return ""
	}
	var rows [][]string
	maxCols := 0
	for _, rm := range rowMatches {
		cellMatches := reCellBlock.FindAllStringSubmatch(rm[1], -1)
		if len(cellMatches) == 0 {
			continue
		}
		row := make([]string, 0, len(cellMatches))
		nonEmpty := false
		for _, cm := range cellMatches {
			cell := strings.ReplaceAll(cleanInlineText(cm[1]), "|", "\\|")
			if cell != "" {
				nonEmpty = true
			}
			row = append(row, cell)
		}
		if nonEmpty {
			if len(row) > maxCols {
				maxCols = len(row)
			}
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 || maxCols == 0 {
		return ""
	}
	var b strings.Builder
	for rIdx, row := range rows {
		for len(row) < maxCols {
			row = append(row, "")
		}
		b.WriteString("| " + strings.Join(row, " | ") + " |\n")
		if rIdx == 0 {
			seps := make([]string, maxCols)
			for i := range seps {
				seps[i] = "---"
			}
			b.WriteString("| " + strings.Join(seps, " | ") + " |\n")
		}
	}
	return strings.TrimSpace(b.String())
}

func cleanInlineText(fragment string) string {
	plain := html.UnescapeString(reAnyTag.ReplaceAllString(fragment, " "))
	plain = strings.ReplaceAll(plain, "\r", " ")
	plain = strings.ReplaceAll(plain, "\n", " ")
	return strings.TrimSpace(reSpaceRun.ReplaceAllString(plain, " "))
}

func normalizeMarkdownWhitespace(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(reSpaceRun.ReplaceAllString(line, " "))
		out = append(out, trimmed)
	}
	joined := strings.Join(out, "\n")
	joined = reMultiBlank.ReplaceAllString(joined, "\n\n")
	return strings.TrimSpace(joined)
}

var antiBotPhrases = []string{
	"enable javascript and cookies to continue",
	"just a moment...",
	"checking your browser before accessing",
	"attention required! | cloudflare",
	"please turn javascript on and reload the page",
	"verify you are human",
	"access denied - sucuri website firewall",
}

func isAntiBotOrJSShell(title, markdown string) bool {
	combined := strings.ToLower(title + "\n" + markdown)
	if utf8.RuneCountInString(markdown) < 800 {
		for _, phrase := range antiBotPhrases {
			if strings.Contains(combined, phrase) {
				return true
			}
		}
	}
	return false
}
