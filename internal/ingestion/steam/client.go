package steam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

var reSlugClean = regexp.MustCompile(`[^a-z0-9-]+`)

type CatalogPrice struct {
	RegionCode  string
	Currency    string
	AmountMinor int64
}

type CatalogGame struct {
	AppID              int
	Slug               string
	Name               string
	Summary            string
	Description        string
	Developer          string
	Publisher          string
	ReleaseDate        *time.Time
	CoverURL           string
	Platforms          []string
	Aliases            []string
	EditionCode        string
	EditionName        string
	EditionDescription string
	Prices             []CatalogPrice
}

type GameBundle struct {
	Game      CatalogGame
	Knowledge []knowledgeentity.DocumentDraft
}

type ClientConfig struct {
	StoreBaseURL     string
	APIBaseURL       string
	CommunityBaseURL string
	Timeout          time.Duration
	MaxRetries       int
}

type Client struct {
	storeBaseURL     string
	apiBaseURL       string
	communityBaseURL string
	maxRetries       int
	http             *http.Client
}

func NewClient(cfg ClientConfig) *Client {
	storeBase := strings.TrimRight(strings.TrimSpace(cfg.StoreBaseURL), "/")
	if storeBase == "" {
		storeBase = "https://store.steampowered.com"
	}
	apiBase := strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/")
	if apiBase == "" {
		apiBase = "https://api.steampowered.com"
	}
	communityBase := strings.TrimRight(strings.TrimSpace(cfg.CommunityBaseURL), "/")
	if communityBase == "" {
		communityBase = "https://steamcommunity.com"
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	retries := cfg.MaxRetries
	if retries <= 0 {
		retries = 2
	}
	return &Client{
		storeBaseURL:     storeBase,
		apiBaseURL:       apiBase,
		communityBaseURL: communityBase,
		maxRetries:       retries,
		http:             &http.Client{Timeout: timeout},
	}
}

type appDetailsEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
}

type appDetailsData struct {
	Type                string          `json:"type"`
	Name                string          `json:"name"`
	SteamAppID          int             `json:"steam_appid"`
	IsFree              bool            `json:"is_free"`
	DetailedDescription string          `json:"detailed_description"`
	AboutTheGame        string          `json:"about_the_game"`
	ShortDescription    string          `json:"short_description"`
	SupportedLanguages  string          `json:"supported_languages"`
	HeaderImage         string          `json:"header_image"`
	Developers          []string        `json:"developers"`
	Publishers          []string        `json:"publishers"`
	PCRequirements      json.RawMessage `json:"pc_requirements"`
	MacRequirements     json.RawMessage `json:"mac_requirements"`
	LinuxRequirements   json.RawMessage `json:"linux_requirements"`
	Platforms           struct {
		Windows bool `json:"windows"`
		Mac     bool `json:"mac"`
		Linux   bool `json:"linux"`
	} `json:"platforms"`
	PriceOverview *struct {
		Currency string `json:"currency"`
		Initial  int64  `json:"initial"`
		Final    int64  `json:"final"`
	} `json:"price_overview"`
	Categories []struct {
		Description string `json:"description"`
	} `json:"categories"`
	Genres []struct {
		Description string `json:"description"`
	} `json:"genres"`
	ReleaseDate struct {
		ComingSoon bool   `json:"coming_soon"`
		Date       string `json:"date"`
	} `json:"release_date"`
}

type steamRequirements struct {
	Minimum     string `json:"minimum"`
	Recommended string `json:"recommended"`
}

func parseRequirements(raw json.RawMessage) steamRequirements {
	trimmed := strings.TrimSpace(string(raw))
	if len(trimmed) < 2 || trimmed[0] != '{' {
		return steamRequirements{}
	}
	var req steamRequirements
	if err := json.Unmarshal(raw, &req); err != nil {
		return steamRequirements{}
	}
	req.Minimum = CleanMarkup(req.Minimum)
	req.Recommended = CleanMarkup(req.Recommended)
	return req
}

type newsResponse struct {
	AppNews struct {
		AppID     int `json:"appid"`
		NewsItems []struct {
			GID      string `json:"gid"`
			Title    string `json:"title"`
			URL      string `json:"url"`
			FeedName string `json:"feedname"`
			Contents string `json:"contents"`
			Date     int64  `json:"date"`
		} `json:"newsitems"`
	} `json:"appnews"`
}

func (c *Client) FetchGameBundle(ctx context.Context, entry RosterEntry, includeKnowledge bool, maxNews int) (GameBundle, error) {
	if entry.AppID <= 0 {
		return GameBundle{}, errors.New("positive Steam AppID is required")
	}
	zhData, err := c.fetchAppDetails(ctx, entry.AppID, "schinese", "cn")
	if err != nil {
		return GameBundle{}, fmt.Errorf("fetch schinese appdetails for %d: %w", entry.AppID, err)
	}
	enData, enErr := c.fetchAppDetails(ctx, entry.AppID, "english", "us")

	name := SanitizeSingleLine(zhData.Name, 160)
	if name == "" && enErr == nil {
		name = SanitizeSingleLine(enData.Name, 160)
	}
	if name == "" {
		return GameBundle{}, fmt.Errorf("app %d missing name", entry.AppID)
	}

	slug := normalizeSlug(entry.Slug)
	if slug == "" && enErr == nil {
		slug = normalizeSlug(enData.Name)
	}
	if slug == "" {
		slug = fmt.Sprintf("steam-%d", entry.AppID)
	}

	summary := SanitizeSingleLine(CleanMarkup(zhData.ShortDescription), 480)
	if summary == "" {
		summary = SanitizeSingleLine(name, 480)
	}

	bodyRaw := zhData.AboutTheGame
	if strings.TrimSpace(bodyRaw) == "" {
		bodyRaw = zhData.DetailedDescription
	}
	description := TruncateRunes(CleanMarkup(bodyRaw), 6000)
	if description == "" {
		description = summary
	}

	developer := SanitizeSingleLine(strings.Join(zhData.Developers, " / "), 160)
	publisher := SanitizeSingleLine(strings.Join(zhData.Publishers, " / "), 160)

	var releaseDate *time.Time
	if !zhData.ReleaseDate.ComingSoon {
		releaseDate = ParseReleaseDate(zhData.ReleaseDate.Date)
		if releaseDate == nil && enErr == nil {
			releaseDate = ParseReleaseDate(enData.ReleaseDate.Date)
		}
	}

	var platforms []string
	if zhData.Platforms.Windows {
		platforms = append(platforms, "pc")
	}
	if zhData.Platforms.Mac {
		platforms = append(platforms, "mac")
	}
	if zhData.Platforms.Linux {
		platforms = append(platforms, "linux")
	}
	if len(platforms) == 0 {
		platforms = []string{"pc"}
	}

	aliases := buildAliases(name, func() string {
		if enErr == nil {
			return enData.Name
		}
		return ""
	}(), entry.ExtraAliases)

	editionName := "标准版"
	editionDesc := fmt.Sprintf("Steam 官方标准版 (AppID %d)", entry.AppID)
	var prices []CatalogPrice
	if zhData.IsFree {
		editionName = "免费开玩"
		editionDesc = fmt.Sprintf("Steam 免费游玩本体 (AppID %d)", entry.AppID)
		prices = append(prices,
			CatalogPrice{RegionCode: "CN", Currency: "CNY", AmountMinor: 0},
			CatalogPrice{RegionCode: "GLOBAL", Currency: "USD", AmountMinor: 0},
		)
	} else {
		if zhData.PriceOverview != nil && len(zhData.PriceOverview.Currency) == 3 && zhData.PriceOverview.Final >= 0 {
			prices = append(prices, CatalogPrice{
				RegionCode:  "CN",
				Currency:    strings.ToUpper(zhData.PriceOverview.Currency),
				AmountMinor: zhData.PriceOverview.Final,
			})
		}
		if enErr == nil && enData.PriceOverview != nil && len(enData.PriceOverview.Currency) == 3 && enData.PriceOverview.Final >= 0 {
			prices = append(prices, CatalogPrice{
				RegionCode:  "GLOBAL",
				Currency:    strings.ToUpper(enData.PriceOverview.Currency),
				AmountMinor: enData.PriceOverview.Final,
			})
		}
	}

	catalogGame := CatalogGame{
		AppID:              entry.AppID,
		Slug:               slug,
		Name:               name,
		Summary:            summary,
		Description:        description,
		Developer:          developer,
		Publisher:          publisher,
		ReleaseDate:        releaseDate,
		CoverURL:           SanitizeSingleLine(zhData.HeaderImage, 1024),
		Platforms:          platforms,
		Aliases:            aliases,
		EditionCode:        "standard",
		EditionName:        editionName,
		EditionDescription: editionDesc,
		Prices:             prices,
	}

	var drafts []knowledgeentity.DocumentDraft
	if includeKnowledge {
		if guide, ok := buildStoreGuideDraft(catalogGame, zhData); ok {
			drafts = append(drafts, guide)
		}
		if maxNews > 0 {
			newsDrafts, _ := c.fetchPatchNoteDrafts(ctx, catalogGame, maxNews)
			drafts = append(drafts, newsDrafts...)
		}
	}

	return GameBundle{Game: catalogGame, Knowledge: drafts}, nil
}

func buildStoreGuideDraft(g CatalogGame, d appDetailsData) (knowledgeentity.DocumentDraft, bool) {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# %s — 游戏概览、核心玩法与硬件配置指南\n\n", g.Name))
	b.WriteString(fmt.Sprintf("- **游戏名称**：%s\n", g.Name))
	if len(g.Aliases) > 0 {
		b.WriteString(fmt.Sprintf("- **英文名 / 常用别名**：%s\n", strings.Join(g.Aliases, "、")))
	}
	if g.Developer != "" {
		b.WriteString(fmt.Sprintf("- **开发商**：%s\n", g.Developer))
	}
	if g.Publisher != "" {
		b.WriteString(fmt.Sprintf("- **发行商**：%s\n", g.Publisher))
	}
	if g.ReleaseDate != nil {
		b.WriteString(fmt.Sprintf("- **发售日期**：%s\n", g.ReleaseDate.Format("2006-01-02")))
	}
	b.WriteString(fmt.Sprintf("- **支持平台**：%s\n", strings.ToUpper(strings.Join(g.Platforms, " / "))))

	var genres []string
	for _, item := range d.Genres {
		if t := SanitizeSingleLine(item.Description, 40); t != "" {
			genres = append(genres, t)
		}
	}
	if len(genres) > 0 {
		b.WriteString(fmt.Sprintf("- **游戏类型**：%s\n", strings.Join(genres, "、")))
	}

	var cats []string
	for _, item := range d.Categories {
		if t := SanitizeSingleLine(item.Description, 40); t != "" {
			cats = append(cats, t)
		}
	}
	if len(cats) > 0 {
		b.WriteString(fmt.Sprintf("- **功能与联机特性**：%s\n", strings.Join(cats, "、")))
	}

	if langs := SanitizeSingleLine(CleanMarkup(d.SupportedLanguages), 300); langs != "" {
		b.WriteString(fmt.Sprintf("- **支持语言**：%s\n", langs))
	}
	if len(g.Prices) > 0 {
		var priceParts []string
		for _, p := range g.Prices {
			if p.AmountMinor == 0 {
				priceParts = append(priceParts, fmt.Sprintf("%s 免费游玩", p.RegionCode))
			} else {
				priceParts = append(priceParts, fmt.Sprintf("%s %s %.2f", p.RegionCode, p.Currency, float64(p.AmountMinor)/100.0))
			}
		}
		b.WriteString(fmt.Sprintf("- **参考售价**：%s\n", strings.Join(priceParts, " | ")))
	}

	b.WriteString("\n## 官方核心设定与玩法介绍\n\n")
	b.WriteString(g.Summary + "\n\n")
	if g.Description != "" && g.Description != g.Summary {
		b.WriteString(TruncateRunes(g.Description, 5000) + "\n")
	}

	pcReq := parseRequirements(d.PCRequirements)
	if pcReq.Minimum != "" || pcReq.Recommended != "" {
		b.WriteString("\n## PC 硬件系统配置要求\n\n")
		if pcReq.Minimum != "" {
			b.WriteString("### 最低配置\n" + TruncateRunes(pcReq.Minimum, 1500) + "\n\n")
		}
		if pcReq.Recommended != "" {
			b.WriteString("### 推荐配置\n" + TruncateRunes(pcReq.Recommended, 1500) + "\n")
		}
	}

	macReq := parseRequirements(d.MacRequirements)
	if macReq.Minimum != "" || macReq.Recommended != "" {
		b.WriteString("\n## macOS 系统配置要求\n\n")
		if macReq.Minimum != "" {
			b.WriteString(TruncateRunes(macReq.Minimum, 1000) + "\n")
		}
		if macReq.Recommended != "" {
			b.WriteString(TruncateRunes(macReq.Recommended, 1000) + "\n")
		}
	}

	draft := knowledgeentity.DocumentDraft{
		SourceType:  "steam_guide",
		Title:       SanitizeSingleLine(fmt.Sprintf("%s 官方玩法设定与硬件配置百科", g.Name), 200),
		SourceURL:   fmt.Sprintf("https://store.steampowered.com/app/%d/", g.AppID),
		GameCode:    g.Slug,
		RegionCode:  "CN",
		ContentText: strings.TrimSpace(b.String()),
	}
	if _, _, _, err := knowledgeentity.NormalizeDraft(draft); err != nil {
		return knowledgeentity.DocumentDraft{}, false
	}
	return draft, true
}

func (c *Client) fetchPatchNoteDrafts(ctx context.Context, g CatalogGame, maxNews int) ([]knowledgeentity.DocumentDraft, error) {
	endpoint := fmt.Sprintf("%s/ISteamNews/GetNewsForApp/v2/?appid=%d&count=8&maxlength=0&feeds=steam_community_announcements", c.apiBaseURL, g.AppID)
	body, err := c.getJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	var parsed newsResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	var drafts []knowledgeentity.DocumentDraft
	for _, item := range parsed.AppNews.NewsItems {
		if len(drafts) >= maxNews {
			break
		}
		cleaned := CleanMarkup(item.Contents)
		if utf8.RuneCountInString(cleaned) < 180 {
			continue
		}
		cleaned = TruncateRunes(cleaned, 6500)
		title := SanitizeSingleLine(item.Title, 180)
		if title == "" {
			continue
		}
		pubDate := ""
		if item.Date > 0 {
			pubDate = time.Unix(item.Date, 0).UTC().Format("2006-01-02")
		}
		sourceURL := strings.TrimSpace(item.URL)
		if _, err := url.ParseRequestURI(sourceURL); err != nil || (!strings.HasPrefix(sourceURL, "http://") && !strings.HasPrefix(sourceURL, "https://")) {
			sourceURL = fmt.Sprintf("https://store.steampowered.com/news/app/%d", g.AppID)
		}

		var content strings.Builder
		content.WriteString(fmt.Sprintf("# %s — 官方公告：%s\n\n", g.Name, title))
		if pubDate != "" {
			content.WriteString(fmt.Sprintf("- **发布日期**：%s\n", pubDate))
		}
		if patch := ExtractPatchVersion(title); patch != "" {
			content.WriteString(fmt.Sprintf("- **关联版本**：%s\n", patch))
		}
		content.WriteString("\n" + cleaned)

		draft := knowledgeentity.DocumentDraft{
			SourceType:   "patch_notes",
			Title:        SanitizeSingleLine(fmt.Sprintf("%s 官方更新公告：%s", g.Name, title), 240),
			SourceURL:    sourceURL,
			GameCode:     g.Slug,
			RegionCode:   "GLOBAL",
			PatchVersion: ExtractPatchVersion(title),
			ContentText:  strings.TrimSpace(content.String()),
		}
		if _, _, _, err := knowledgeentity.NormalizeDraft(draft); err == nil {
			drafts = append(drafts, draft)
		}
	}
	return drafts, nil
}

func (c *Client) fetchAppDetails(ctx context.Context, appID int, lang, cc string) (appDetailsData, error) {
	endpoint := fmt.Sprintf("%s/api/appdetails?appids=%d&l=%s&cc=%s", c.storeBaseURL, appID, url.QueryEscape(lang), url.QueryEscape(cc))
	body, err := c.getJSON(ctx, endpoint)
	if err != nil {
		return appDetailsData{}, err
	}
	var outer map[string]appDetailsEnvelope
	if err := json.Unmarshal(body, &outer); err != nil {
		return appDetailsData{}, fmt.Errorf("decode appdetails envelope: %w", err)
	}
	env, ok := outer[strconv.Itoa(appID)]
	if !ok || !env.Success || len(env.Data) == 0 {
		return appDetailsData{}, fmt.Errorf("steam appdetails unsuccessful for %d", appID)
	}
	var data appDetailsData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return appDetailsData{}, fmt.Errorf("decode appdetails data: %w", err)
	}
	return data, nil
}

func (c *Client) getJSON(ctx context.Context, endpoint string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 1500 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "XiaoLanHe-CatalogSync/1.0")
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

func normalizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = reSlugClean.ReplaceAllString(s, "")
	s = strings.Trim(s, "-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	if len(s) > 64 {
		s = strings.Trim(s[:64], "-")
	}
	return s
}

func buildAliases(primaryName, englishName string, extras []string) []string {
	seen := map[string]bool{
		strings.ToLower(strings.TrimSpace(primaryName)): true,
	}
	var out []string
	add := func(candidate string) {
		v := SanitizeSingleLine(candidate, 80)
		key := strings.ToLower(v)
		if v == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, v)
	}
	if englishName != "" {
		add(englishName)
	}
	for _, extra := range extras {
		add(extra)
	}
	return out
}
