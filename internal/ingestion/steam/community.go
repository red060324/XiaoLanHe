package steam

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	communityentity "github.com/red060324/XiaoLanHe/internal/community/entity"
)

const (
	minReviewRunes  = 45
	maxReviewRunes  = 4000
	maxNewsBodyRune = 4500
	maxPostTitle    = 140
)

var (
	reCardTitle         = regexp.MustCompile(`(?is)<div class="title">(.*?)</div>`)
	reCardHours         = regexp.MustCompile(`(?is)<div class="hours">(.*?)</div>`)
	reDatePosted        = regexp.MustCompile(`(?is)<div class="date_posted">(.*?)</div>`)
	reCompBanner        = regexp.MustCompile(`(?is)<div class="received_compensation">.*?</div>`)
	reEarlyAccess       = regexp.MustCompile(`(?is)<div class="early_access_review">.*?</div>`)
	reModalContentURL   = regexp.MustCompile(`(?i)data-modal-content-url=["']([^"']+)["']`)
	reSteamReviewLink   = regexp.MustCompile(`(?i)https://steamcommunity\.com/(profiles|id)/([^/"'<>\s?#]+)/recommended/(\d+)/?`)
	reSteamHours        = regexp.MustCompile(`(\d{1,3}(?:,\d{3})+(?:\.\d+)?|\d+(?:\.\d+)?)`)
	reASCIIArtJunk      = regexp.MustCompile(`[⠀-⣿░▒▓█▄▀■□◆◇●○★☆▲△▼▽]{6,}`)
	reReviewChineseDate = regexp.MustCompile(`(\d{4})\s*年\s*(\d{1,2})\s*月\s*(\d{1,2})\s*日`)
	reReviewISODate     = regexp.MustCompile(`\b(\d{4})[-/](\d{1,2})[-/](\d{1,2})\b`)
	reReviewEnglishDate = regexp.MustCompile(`(?i)\b(?:(Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|Jun(?:e)?|Jul(?:y)?|Aug(?:ust)?|Sep(?:tember)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)\s+(\d{1,2}),?\s+(\d{4})|(\d{1,2})\s+(Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|Jun(?:e)?|Jul(?:y)?|Aug(?:ust)?|Sep(?:tember)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?),?\s+(\d{4}))\b`)
)

// SteamReview represents a cleaned top-rated Simplified Chinese review parsed
// from Steam Community's public reviews page.
type SteamReview struct {
	Recommended       bool
	PlaytimeHours     string
	DatePosted        string
	SourceURL         string
	SourcePublishedAt string
	Body              string
}

// CommunityPostSeed is the portable JSON format produced by --export and
// consumed by --import in cmd/ingest-community.
type CommunityPostSeed struct {
	GameSlug          string   `json:"gameSlug"`
	GameName          string   `json:"gameName"`
	AppID             int      `json:"appId"`
	Title             string   `json:"title"`
	Summary           string   `json:"summary,omitempty"`
	Content           string   `json:"content"`
	Topics            []string `json:"topics"`
	AuthorHandle      string   `json:"authorHandle"`
	OfficialChannel   string   `json:"officialChannel,omitempty"`
	SourceKind        string   `json:"sourceKind"` // "review" | "news"
	SourceRef         string   `json:"sourceRef"`
	ContentOrigin     string   `json:"contentOrigin,omitempty"`
	SourceName        string   `json:"sourceName,omitempty"`
	SourceURL         string   `json:"sourceUrl,omitempty"`
	SourcePublishedAt string   `json:"sourcePublishedAt,omitempty"`
	PlaytimeHours     string   `json:"playtimeHours,omitempty"`
	Recommended       *bool    `json:"recommended,omitempty"`
}

// CommunityExportBundle wraps exported Steam community seeds with metadata.
type CommunityExportBundle struct {
	ExportedAt string              `json:"exportedAt"`
	GamesCount int                 `json:"gamesCount"`
	Posts      []CommunityPostSeed `json:"posts"`
}

var demoReviewerHandles = []string{
	"demo_player_k",
	"demo_player_m",
	"demo_player_y",
	"demo_player_z",
	"demo_player_s",
}

// FetchTopChineseReviews fetches top-rated Simplified Chinese player reviews
// from Steam Community's public reviews page and filters short/noisy entries.
func (c *Client) FetchTopChineseReviews(ctx context.Context, appID, maxCount int) ([]SteamReview, error) {
	if maxCount <= 0 {
		return nil, nil
	}
	endpoint := fmt.Sprintf("%s/app/%d/reviews/?browsefilter=toprated&l=schinese&filterLanguage=schinese", c.communityBaseURL, appID)
	body, err := c.getHTML(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return ParseSteamCommunityReviewsHTML(string(body), maxCount), nil
}

// ParseSteamCommunityReviewsHTML extracts clean Simplified Chinese player
// reviews from Steam Community apphub review cards.
func ParseSteamCommunityReviewsHTML(rawHTML string, maxCount int) []SteamReview {
	if maxCount <= 0 || strings.TrimSpace(rawHTML) == "" {
		return nil
	}
	cards := strings.Split(rawHTML, `<div class="apphub_Card modalContentLink`)
	if len(cards) <= 1 {
		// Fallback split when card wrapper classes vary slightly.
		cards = strings.Split(rawHTML, `<div class="apphub_CardContentMain">`)
	}
	out := make([]SteamReview, 0, maxCount)
	seen := make(map[string]bool)
	for _, card := range cards[1:] {
		if len(out) >= maxCount {
			break
		}
		textIdx := strings.Index(card, `<div class="apphub_CardTextContent">`)
		if textIdx < 0 {
			continue
		}
		headerPart := card[:textIdx]
		textPart := card[textIdx+len(`<div class="apphub_CardTextContent">`):]
		if cut := strings.Index(textPart, `<div class="apphub_CardContentAuthorBlock`); cut >= 0 {
			textPart = textPart[:cut]
		} else if cut := strings.Index(textPart, `<div class="UserReviewCardContent_Footer`); cut >= 0 {
			textPart = textPart[:cut]
		}

		recommended := true
		if m := reCardTitle.FindStringSubmatch(headerPart); len(m) == 2 {
			t := strings.TrimSpace(CleanMarkup(m[1]))
			if strings.Contains(t, "不推荐") || strings.Contains(strings.ToLower(t), "not recommended") {
				recommended = false
			}
		}
		hours := ""
		if m := reCardHours.FindStringSubmatch(headerPart); len(m) == 2 {
			if hm := reSteamHours.FindStringSubmatch(m[1]); len(hm) == 2 {
				hours = strings.ReplaceAll(hm[1], ",", "")
			}
		}
		datePosted := ""
		if m := reDatePosted.FindStringSubmatch(textPart); len(m) == 2 {
			datePosted = SanitizeSingleLine(CleanMarkup(m[1]), 48)
		}
		sourcePublishedAt := parseStrictReviewDate(datePosted)
		sourceURL := extractReviewSourceURL(card)

		cleaned := reDatePosted.ReplaceAllString(textPart, "")
		cleaned = reCompBanner.ReplaceAllString(cleaned, "")
		cleaned = reEarlyAccess.ReplaceAllString(cleaned, "")
		cleaned = CleanMarkup(cleaned)
		cleaned = strings.TrimSpace(cleaned)
		if !isMeaningfulReview(cleaned) {
			continue
		}
		cleaned = TruncateRunes(cleaned, maxReviewRunes)
		dedupKey := strings.ToLower(TruncateRunes(cleaned, 80))
		if seen[dedupKey] {
			continue
		}
		seen[dedupKey] = true
		out = append(out, SteamReview{
			Recommended:       recommended,
			PlaytimeHours:     hours,
			DatePosted:        datePosted,
			SourceURL:         sourceURL,
			SourcePublishedAt: sourcePublishedAt,
			Body:              cleaned,
		})
	}
	return out
}

func extractReviewSourceURL(card string) string {
	if m := reModalContentURL.FindStringSubmatch(card); len(m) == 2 {
		if safe := validateHTTPSURL(html.UnescapeString(m[1])); safe != "" {
			return safe
		}
	}
	if match := reSteamReviewLink.FindString(card); match != "" {
		if safe := validateHTTPSURL(html.UnescapeString(match)); safe != "" {
			return safe
		}
	}
	return ""
}

func validateHTTPSURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 || strings.Contains(trimmed, "\\") {
		return ""
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return ""
		}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" || parsed.User != nil {
		return ""
	}
	return trimmed
}

// parseStrictReviewDate extracts YYYY-MM-DD ONLY when an explicit 4-digit year is present.
func parseStrictReviewDate(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if m := reReviewChineseDate.FindStringSubmatch(s); len(m) == 4 {
		return formatValidatedDate(m[1], m[2], m[3])
	}
	if m := reReviewISODate.FindStringSubmatch(s); len(m) == 4 {
		return formatValidatedDate(m[1], m[2], m[3])
	}
	if m := reReviewEnglishDate.FindString(s); m != "" {
		cleaned := strings.ReplaceAll(m, ",", "")
		for _, layout := range []string{"Jan 2 2006", "January 2 2006", "2 Jan 2006", "2 January 2006"} {
			if t, err := time.Parse(layout, cleaned); err == nil {
				return t.Format(time.DateOnly)
			}
		}
	}
	return ""
}

func formatValidatedDate(yStr, mStr, dStr string) string {
	year, errY := strconv.Atoi(yStr)
	month, errM := strconv.Atoi(mStr)
	day, errD := strconv.Atoi(dStr)
	if errY != nil || errM != nil || errD != nil || year < 1970 || month < 1 || month > 12 || day < 1 || day > 31 {
		return ""
	}
	candidate := fmt.Sprintf("%04d-%02d-%02d", year, month, day)
	if _, err := time.Parse(time.DateOnly, candidate); err != nil {
		return ""
	}
	return candidate
}

// buildReviewSourceRef constructs a deterministic, position-independent key
// from the validated Steam review permalink, or falls back to a stable SHA-256
// digest of appID + source date + normalized leading body runes.
func buildReviewSourceRef(appID int, rev SteamReview) string {
	if rev.SourceURL != "" {
		if m := reSteamReviewLink.FindStringSubmatch(rev.SourceURL); len(m) == 4 {
			kind := strings.ToLower(m[1])
			ident := strings.ToLower(strings.TrimSpace(m[2]))
			if ident != "" {
				ref := fmt.Sprintf("steam:review:%d:%s:%s", appID, kind, ident)
				if utf8.RuneCountInString(ref) <= 160 {
					return ref
				}
			}
		}
	}
	normBody := strings.ToLower(strings.TrimSpace(reSpaceRun.ReplaceAllString(TruncateRunes(rev.Body, 200), " ")))
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s", appID, rev.SourcePublishedAt, normBody)))
	return fmt.Sprintf("steam:review:%d:hash:%s", appID, hex.EncodeToString(sum[:8]))
}

func isMeaningfulReview(text string) bool {
	if utf8.RuneCountInString(text) < minReviewRunes {
		return false
	}
	if reASCIIArtJunk.MatchString(text) {
		return false
	}
	// Require enough CJK or alphanumeric content so pure punctuation/emoji spam is dropped.
	meaningful := 0
	for _, r := range text {
		if unicode.Is(unicode.Han, r) || unicode.IsLetter(r) || unicode.IsDigit(r) {
			meaningful++
		}
	}
	return meaningful >= 30
}

func formatBracketedGameName(displayName string) string {
	trimmed := strings.TrimSpace(displayName)
	if strings.HasPrefix(trimmed, "《") && strings.HasSuffix(trimmed, "》") {
		return trimmed
	}
	return "《" + trimmed + "》"
}

func truncateAtParagraphBoundary(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return strings.TrimSpace(s)
	}
	runes := []rune(s)
	prefix := string(runes[:maxRunes])

	if idx := strings.LastIndex(prefix, "\n\n"); idx > 0 && utf8.RuneCountInString(prefix[:idx]) >= maxRunes/2 {
		return strings.TrimSpace(prefix[:idx])
	}
	if idx := strings.LastIndex(prefix, "\n"); idx > 0 && utf8.RuneCountInString(prefix[:idx]) >= (maxRunes*6)/10 {
		return strings.TrimSpace(prefix[:idx])
	}
	for i := len(runes[:maxRunes]) - 1; i >= (maxRunes*7)/10; i-- {
		switch runes[i] {
		case ' ', '\t', '。', '！', '？', '；':
			return strings.TrimSpace(string(runes[:i+1]))
		}
	}
	return strings.TrimSpace(prefix)
}

// FetchCommunityBundle gathers top Chinese player reviews and official Steam
// announcements for a roster game and normalizes them into CommunityPostSeed
// records compliant with community/entity.PostDraft.Normalize().
func (c *Client) FetchCommunityBundle(
	ctx context.Context,
	entry RosterEntry,
	gameName string,
	maxReviews int,
	maxNews int,
) ([]CommunityPostSeed, error) {
	displayName := strings.TrimSpace(gameName)
	if displayName == "" {
		if len(entry.ExtraAliases) > 0 {
			displayName = entry.ExtraAliases[0]
		} else {
			displayName = entry.Slug
		}
	}
	bracketedGame := formatBracketedGameName(displayName)
	slug := normalizeSlug(entry.Slug)
	var seeds []CommunityPostSeed

	if maxReviews > 0 {
		reviews, err := c.FetchTopChineseReviews(ctx, entry.AppID, maxReviews)
		if err != nil {
			slog.Warn("fetch Steam community reviews failed; continuing", "appid", entry.AppID, "slug", slug, "error", err)
		} else {
			for idx, rev := range reviews {
				rec := rev.Recommended
				verdict := "推荐"
				if !rev.Recommended {
					verdict = "不推荐"
				}
				snippet := reviewHeadlineSnippet(rev.Body, 42)
				title := fmt.Sprintf("%s玩家评测（%s", bracketedGame, verdict)
				if rev.PlaytimeHours != "" {
					title += fmt.Sprintf(" · %sh", rev.PlaytimeHours)
				}
				title += "）：" + snippet
				title = SanitizeSingleLine(title, maxPostTitle)

				var content strings.Builder
				content.WriteString(rev.Body)
				content.WriteString("\n\n---\n")
				meta := fmt.Sprintf("> 来源：Steam 社区精选玩家评测 · %s", verdict)
				if rev.PlaytimeHours != "" {
					meta += fmt.Sprintf(" · 游玩时长 %s 小时", rev.PlaytimeHours)
				}
				if rev.DatePosted != "" {
					meta += " · " + rev.DatePosted
				}
				content.WriteString(meta)

				body := TruncateRunes(strings.TrimSpace(content.String()), 9800)
				handle := demoReviewerHandles[(entry.AppID+idx)%len(demoReviewerHandles)]
				topics := []string{"游戏评测"}
				seed := CommunityPostSeed{
					GameSlug:          slug,
					GameName:          displayName,
					AppID:             entry.AppID,
					Title:             title,
					Content:           body,
					Topics:            topics,
					AuthorHandle:      handle,
					OfficialChannel:   "Steam",
					SourceKind:        "review",
					SourceRef:         buildReviewSourceRef(entry.AppID, rev),
					ContentOrigin:     string(communityentity.OriginRepost),
					SourceName:        "Steam 玩家原评",
					SourceURL:         rev.SourceURL,
					SourcePublishedAt: rev.SourcePublishedAt,
					PlaytimeHours:     rev.PlaytimeHours,
					Recommended:       &rec,
				}
				if validateSeedDraft(seed) {
					seeds = append(seeds, seed)
				}
			}
		}
	}

	if maxNews > 0 {
		newsItems, err := c.fetchRawNews(ctx, entry.AppID, maxNews)
		if err != nil {
			slog.Warn("fetch Steam news failed; continuing", "appid", entry.AppID, "slug", slug, "error", err)
		} else {
			for _, item := range newsItems {
				rawTitle := SanitizeSingleLine(html.UnescapeString(item.Title), 96)
				cleaned := CleanMarkup(item.Contents)
				if rawTitle == "" || utf8.RuneCountInString(cleaned) < 50 {
					continue
				}
				title := SanitizeSingleLine(fmt.Sprintf("%s游戏方公告：%s", bracketedGame, rawTitle), maxPostTitle)
				sourceURL := validateHTTPSURL(item.URL)
				if sourceURL == "" {
					sourceURL = fmt.Sprintf("https://store.steampowered.com/news/app/%d", entry.AppID)
				}
				pubDate := ""
				var content strings.Builder
				if item.Date > 0 {
					pubDate = time.Unix(item.Date, 0).UTC().Format(time.DateOnly)
					content.WriteString(fmt.Sprintf("**发布日期**：%s\n\n", pubDate))
				}
				content.WriteString(truncateAtParagraphBoundary(cleaned, maxNewsBodyRune))
				content.WriteString(fmt.Sprintf("\n\n---\n> 来源：Steam 游戏方公告（%s）", sourceURL))

				topics := []string{"游戏资讯"}
				seed := CommunityPostSeed{
					GameSlug:          slug,
					GameName:          displayName,
					AppID:             entry.AppID,
					Title:             title,
					Content:           TruncateRunes(strings.TrimSpace(content.String()), 9800),
					Topics:            topics,
					AuthorHandle:      "demo_steam_news",
					OfficialChannel:   "PC 游戏",
					SourceKind:        "news",
					SourceRef:         fmt.Sprintf("steam:news:%d:%s", entry.AppID, strings.TrimSpace(item.GID)),
					ContentOrigin:     string(communityentity.OriginOfficialNotice),
					SourceName:        "Steam 游戏方公告",
					SourceURL:         sourceURL,
					SourcePublishedAt: pubDate,
				}
				if validateSeedDraft(seed) {
					seeds = append(seeds, seed)
				}
			}
		}
	}

	if len(seeds) == 0 {
		return nil, fmt.Errorf("no community seeds fetched for appid=%d (%s)", entry.AppID, slug)
	}
	return seeds, nil
}

type rawNewsItem struct {
	GID      string
	Title    string
	URL      string
	Contents string
	Date     int64
}

func (c *Client) fetchRawNews(ctx context.Context, appID, maxNews int) ([]rawNewsItem, error) {
	endpoint := fmt.Sprintf("%s/ISteamNews/GetNewsForApp/v2/?appid=%d&count=%d&maxlength=0&feeds=steam_community_announcements", c.apiBaseURL, appID, maxNews+3)
	body, err := c.getJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	var parsed newsResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode steam news: %w", err)
	}
	out := make([]rawNewsItem, 0, maxNews)
	for _, it := range parsed.AppNews.NewsItems {
		if len(out) >= maxNews {
			break
		}
		if strings.TrimSpace(it.Contents) == "" || strings.TrimSpace(it.Title) == "" {
			continue
		}
		out = append(out, rawNewsItem{
			GID:      it.GID,
			Title:    it.Title,
			URL:      it.URL,
			Contents: it.Contents,
			Date:     it.Date,
		})
	}
	return out, nil
}

func (c *Client) getHTML(ctx context.Context, endpoint string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 1200 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "text/html,application/xhtml+xml")
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.6")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("HTTP %d from %s", resp.StatusCode, endpoint)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, endpoint)
		}
		return body, nil
	}
	return nil, lastErr
}

func reviewHeadlineSnippet(body string, maxRunes int) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "#>-*•· "))
		if utf8.RuneCountInString(line) >= 8 {
			return SanitizeSingleLine(line, maxRunes)
		}
	}
	return SanitizeSingleLine(body, maxRunes)
}

func validateSeedDraft(seed CommunityPostSeed) bool {
	draft := communityentity.PostDraft{
		GameID:  1,
		Title:   seed.Title,
		Content: seed.Content,
		Topics:  seed.Topics,
	}
	_, err := draft.Normalize()
	return err == nil
}
