package steam

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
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
	reCardTitle    = regexp.MustCompile(`(?is)<div class="title">(.*?)</div>`)
	reCardHours    = regexp.MustCompile(`(?is)<div class="hours">(.*?)</div>`)
	reDatePosted   = regexp.MustCompile(`(?is)<div class="date_posted">(.*?)</div>`)
	reCompBanner   = regexp.MustCompile(`(?is)<div class="received_compensation">.*?</div>`)
	reEarlyAccess  = regexp.MustCompile(`(?is)<div class="early_access_review">.*?</div>`)
	reSteamHours   = regexp.MustCompile(`(\d+(?:\.\d+)?)`)
	reASCIIArtJunk = regexp.MustCompile(`[⠀-⣿░▒▓█▄▀■□◆◇●○★☆▲△▼▽]{6,}`)
)

// SteamReview represents a cleaned top-rated Simplified Chinese review parsed
// from Steam Community's public reviews page.
type SteamReview struct {
	Recommended   bool
	PlaytimeHours string
	DatePosted    string
	Body          string
}

// CommunityPostSeed is the portable JSON format produced by --export and
// consumed by --import in cmd/ingest-community.
type CommunityPostSeed struct {
	GameSlug        string   `json:"gameSlug"`
	GameName        string   `json:"gameName"`
	AppID           int      `json:"appId"`
	Title           string   `json:"title"`
	Content         string   `json:"content"`
	Topics          []string `json:"topics"`
	AuthorHandle    string   `json:"authorHandle"`
	OfficialChannel string   `json:"officialChannel,omitempty"`
	SourceKind      string   `json:"sourceKind"` // "review" | "news"
	SourceRef       string   `json:"sourceRef"`
	PlaytimeHours   string   `json:"playtimeHours,omitempty"`
	Recommended     *bool    `json:"recommended,omitempty"`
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
				hours = hm[1]
			}
		}
		datePosted := ""
		if m := reDatePosted.FindStringSubmatch(textPart); len(m) == 2 {
			datePosted = SanitizeSingleLine(CleanMarkup(m[1]), 48)
		}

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
			Recommended:   recommended,
			PlaytimeHours: hours,
			DatePosted:    datePosted,
			Body:          cleaned,
		})
	}
	return out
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
				title := fmt.Sprintf("《%s》玩家评测（%s", displayName, verdict)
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
				topics := []string{"游戏评测", "日常分享"}
				if rev.Recommended && utf8.RuneCountInString(rev.Body) >= 180 {
					topics = []string{"游戏评测", "攻略心得"}
				}
				seed := CommunityPostSeed{
					GameSlug:        slug,
					GameName:        displayName,
					AppID:           entry.AppID,
					Title:           title,
					Content:         body,
					Topics:          topics,
					AuthorHandle:    handle,
					OfficialChannel: "Steam",
					SourceKind:      "review",
					SourceRef:       fmt.Sprintf("steam:review:%d:%d", entry.AppID, idx+1),
					PlaytimeHours:   rev.PlaytimeHours,
					Recommended:     &rec,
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
				title := SanitizeSingleLine(fmt.Sprintf("《%s》官方公告：%s", displayName, rawTitle), maxPostTitle)
				sourceURL := strings.TrimSpace(item.URL)
				if _, uErr := url.ParseRequestURI(sourceURL); uErr != nil || (!strings.HasPrefix(sourceURL, "http://") && !strings.HasPrefix(sourceURL, "https://")) {
					sourceURL = fmt.Sprintf("https://store.steampowered.com/news/app/%d", entry.AppID)
				}
				var content strings.Builder
				if item.Date > 0 {
					content.WriteString(fmt.Sprintf("**发布日期**：%s\n\n", time.Unix(item.Date, 0).UTC().Format("2006-01-02")))
				}
				content.WriteString(TruncateRunes(cleaned, maxNewsBodyRune))
				content.WriteString(fmt.Sprintf("\n\n---\n> 来源：Steam 官方公告（%s）", sourceURL))

				topics := []string{"游戏资讯", "版本更新"}
				seed := CommunityPostSeed{
					GameSlug:        slug,
					GameName:        displayName,
					AppID:           entry.AppID,
					Title:           title,
					Content:         TruncateRunes(strings.TrimSpace(content.String()), 9800),
					Topics:          topics,
					AuthorHandle:    "demo_steam_news",
					OfficialChannel: "PC 游戏",
					SourceKind:      "news",
					SourceRef:       fmt.Sprintf("steam:news:%d:%s", entry.AppID, strings.TrimSpace(item.GID)),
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
	endpoint := fmt.Sprintf("%s/ISteamNews/GetNewsForApp/v2/?appid=%d&count=%d&maxlength=6000&feeds=steam_community_announcements", c.apiBaseURL, appID, maxNews+3)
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
