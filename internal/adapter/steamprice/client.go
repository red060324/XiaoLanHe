package steamprice

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	redisclient "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/attribute"

	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

const (
	defaultBaseURL       = "https://store.steampowered.com"
	defaultTimeout       = 4 * time.Second
	defaultSearchTTL     = 6 * time.Hour
	defaultPriceTTL      = 30 * time.Minute
	maxSteamBodyBytes    = 1 << 20
	steamClientUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"
)

type KVCache interface {
	Get(ctx context.Context, key string) (string, bool)
	Set(ctx context.Context, key, val string, ttl time.Duration)
}

type RedisCache struct {
	client *redisclient.Client
	prefix string
}

func NewRedisCache(client *redisclient.Client, keyPrefix string) *RedisCache {
	if client == nil {
		return nil
	}
	p := strings.TrimRight(strings.TrimSpace(keyPrefix), ":")
	if p == "" {
		p = "xlh"
	}
	return &RedisCache{client: client, prefix: p}
}

func (r *RedisCache) Get(ctx context.Context, key string) (string, bool) {
	if r == nil || r.client == nil {
		return "", false
	}
	val, err := r.client.Get(ctx, r.prefix+":"+key).Result()
	if err != nil || val == "" {
		return "", false
	}
	return val, true
}

func (r *RedisCache) Set(ctx context.Context, key, val string, ttl time.Duration) {
	if r == nil || r.client == nil || val == "" {
		return
	}
	_ = r.client.Set(ctx, r.prefix+":"+key, val, ttl).Err()
}

type RegionSpec struct {
	Code string
	Name string
}

var defaultRegions = []RegionSpec{
	{Code: "CN", Name: "国区 (中国大陆)"},
	{Code: "HK", Name: "港区 (中国香港)"},
	{Code: "TW", Name: "台区 (中国台湾)"},
	{Code: "US", Name: "美区 (美国)"},
	{Code: "JP", Name: "日区 (日本)"},
}

var optionalRegionHints = []struct {
	spec     RegionSpec
	keywords []string
}{
	{RegionSpec{Code: "DE", Name: "欧区 (欧元)"}, []string{"欧区", "欧洲", "欧元", "德区", "eur"}},
	{RegionSpec{Code: "GB", Name: "英区 (英国)"}, []string{"英区", "英国", "英镑", "gbp"}},
	{RegionSpec{Code: "KR", Name: "韩区 (韩国)"}, []string{"韩区", "韩国", "韩元", "krw"}},
	{RegionSpec{Code: "BR", Name: "巴区 (巴西)"}, []string{"巴区", "巴西", "brl"}},
	{RegionSpec{Code: "UA", Name: "乌区 (乌克兰)"}, []string{"乌区", "乌克兰", "uah"}},
	{RegionSpec{Code: "RU", Name: "俄区 (俄罗斯)"}, []string{"俄区", "俄罗斯", "卢布", "rub"}},
	{RegionSpec{Code: "AU", Name: "澳区 (澳大利亚)"}, []string{"澳区", "澳洲", "澳大利亚", "aud"}},
	{RegionSpec{Code: "CA", Name: "加区 (加拿大)"}, []string{"加区", "加拿大", "cad"}},
	{RegionSpec{Code: "TR", Name: "土区 (土耳其/MENA)"}, []string{"土区", "土耳其"}},
	{RegionSpec{Code: "AR", Name: "阿区 (阿根廷/LATAM)"}, []string{"阿区", "阿根廷"}},
}

type Config struct {
	BaseURL   string
	Timeout   time.Duration
	SearchTTL time.Duration
	PriceTTL  time.Duration
	Regions   []string
}

type Client struct {
	baseURL        string
	searchTTL      time.Duration
	priceTTL       time.Duration
	defaultRegions []RegionSpec
	cache          KVCache
	http           *http.Client
}

func NewClient(cfg Config, cache KVCache) *Client {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	sTTL := cfg.SearchTTL
	if sTTL <= 0 {
		sTTL = defaultSearchTTL
	}
	pTTL := cfg.PriceTTL
	if pTTL <= 0 {
		pTTL = defaultPriceTTL
	}
	return &Client{
		baseURL:        base,
		searchTTL:      sTTL,
		priceTTL:       pTTL,
		defaultRegions: resolveConfiguredRegions(cfg.Regions),
		cache:          cache,
		http:           &http.Client{Timeout: timeout},
	}
}

func resolveConfiguredRegions(codes []string) []RegionSpec {
	if len(codes) == 0 {
		return append([]RegionSpec(nil), defaultRegions...)
	}
	known := make(map[string]RegionSpec, len(defaultRegions)+len(optionalRegionHints))
	for _, r := range defaultRegions {
		known[r.Code] = r
	}
	for _, h := range optionalRegionHints {
		known[h.spec.Code] = h.spec
	}
	seen := make(map[string]bool, len(codes))
	out := make([]RegionSpec, 0, len(codes))
	for _, raw := range codes {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if len(code) != 2 || seen[code] {
			continue
		}
		seen[code] = true
		if spec, ok := known[code]; ok {
			out = append(out, spec)
		} else {
			out = append(out, RegionSpec{Code: code, Name: code})
		}
	}
	if len(out) == 0 {
		return append([]RegionSpec(nil), defaultRegions...)
	}
	return out
}

type cachedAppHit struct {
	AppID int64  `json:"appId"`
	Title string `json:"title"`
}

func (c *Client) LookupMultiRegion(ctx context.Context, gameQuery string, messageHint string) (quote assistant.LiveGamePriceQuote, found bool, err error) {
	cleanQuery := normalizeGameSearchTerm(gameQuery)
	if cleanQuery == "" {
		return assistant.LiveGamePriceQuote{}, false, nil
	}

	ctx, span := telemetry.StartSpan(ctx, "assistant.steam_price.lookup", attribute.String("game.query", cleanQuery))
	defer func() {
		span.SetAttributes(
			attribute.Bool("steam.found", found),
			attribute.Int64("steam.app_id", quote.AppID),
			attribute.Int("steam.regions", len(quote.Regions)),
		)
		telemetry.RecordError(span, err)
		span.End()
	}()

	hit, ok, searchErr := c.resolveSteamApp(ctx, cleanQuery)
	if searchErr != nil {
		return assistant.LiveGamePriceQuote{}, false, searchErr
	}
	if !ok || hit.AppID <= 0 {
		return assistant.LiveGamePriceQuote{}, false, nil
	}

	regions := selectTargetRegions(c.defaultRegions, gameQuery+" "+messageHint)
	results := make([]assistant.RegionalPriceRow, len(regions))
	validMask := make([]bool, len(regions))

	var wg sync.WaitGroup
	for i, reg := range regions {
		idx := i
		spec := reg
		wg.Add(1)
		go func() {
			defer wg.Done()
			row, rowOK := c.fetchRegionalPrice(ctx, hit.AppID, spec)
			if rowOK {
				results[idx] = row
				validMask[idx] = true
			}
		}()
	}
	wg.Wait()

	rows := make([]assistant.RegionalPriceRow, 0, len(regions))
	isFree := false
	for i, ok := range validMask {
		if ok {
			if results[i].IsFree {
				isFree = true
			}
			rows = append(rows, results[i])
		}
	}
	if len(rows) == 0 {
		return assistant.LiveGamePriceQuote{}, false, nil
	}

	storeURL := fmt.Sprintf("https://store.steampowered.com/app/%d/", hit.AppID)
	quote = assistant.LiveGamePriceQuote{
		Platform: "Steam",
		AppID:    hit.AppID,
		Title:    hit.Title,
		StoreURL: storeURL,
		IsFree:   isFree,
		Regions:  rows,
	}
	quote.Formatted = formatMultiRegionMarkdown(quote)
	return quote, true, nil
}

func (c *Client) resolveSteamApp(ctx context.Context, query string) (cachedAppHit, bool, error) {
	cacheKey := "steam:search:" + strings.ToLower(query)
	if c.cache != nil {
		if raw, ok := c.cache.Get(ctx, cacheKey); ok {
			var hit cachedAppHit
			if json.Unmarshal([]byte(raw), &hit) == nil && hit.AppID > 0 {
				return hit, true, nil
			}
		}
	}

	for _, lang := range []string{"schinese", "english"} {
		hit, ok, err := c.queryStoreSearch(ctx, query, lang)
		if err != nil {
			return cachedAppHit{}, false, err
		}
		if ok {
			if c.cache != nil {
				if raw, mErr := json.Marshal(hit); mErr == nil {
					c.cache.Set(ctx, cacheKey, string(raw), c.searchTTL)
				}
			}
			return hit, true, nil
		}
	}
	return cachedAppHit{}, false, nil
}

func (c *Client) queryStoreSearch(ctx context.Context, query, lang string) (cachedAppHit, bool, error) {
	u := fmt.Sprintf("%s/api/storesearch/?term=%s&l=%s&cc=CN", c.baseURL, url.QueryEscape(query), lang)
	body, err := c.doGET(ctx, u)
	if err != nil {
		return cachedAppHit{}, false, err
	}
	var parsed struct {
		Items []struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
			Name string `json:"name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return cachedAppHit{}, false, err
	}
	for _, it := range parsed.Items {
		if it.ID > 0 && (it.Type == "" || it.Type == "app") {
			return cachedAppHit{AppID: it.ID, Title: strings.TrimSpace(it.Name)}, true, nil
		}
	}
	return cachedAppHit{}, false, nil
}

func (c *Client) fetchRegionalPrice(ctx context.Context, appID int64, spec RegionSpec) (assistant.RegionalPriceRow, bool) {
	cacheKey := fmt.Sprintf("steam:price:%d:%s", appID, spec.Code)
	if c.cache != nil {
		if raw, ok := c.cache.Get(ctx, cacheKey); ok {
			var row assistant.RegionalPriceRow
			if json.Unmarshal([]byte(raw), &row) == nil && (row.IsFree || row.Currency != "") {
				return row, true
			}
		}
	}

	u := fmt.Sprintf("%s/api/appdetails?appids=%d&cc=%s&l=schinese&filters=basic,price_overview", c.baseURL, appID, spec.Code)
	body, err := c.doGET(ctx, u)
	if err != nil {
		return assistant.RegionalPriceRow{}, false
	}

	var envelope map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			Name          string `json:"name"`
			IsFree        bool   `json:"is_free"`
			PriceOverview *struct {
				Currency         string `json:"currency"`
				Initial          int64  `json:"initial"`
				Final            int64  `json:"final"`
				DiscountPercent  int    `json:"discount_percent"`
				InitialFormatted string `json:"initial_formatted"`
				FinalFormatted   string `json:"final_formatted"`
			} `json:"price_overview"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return assistant.RegionalPriceRow{}, false
	}
	entry, ok := envelope[fmt.Sprintf("%d", appID)]
	if !ok || !entry.Success {
		return assistant.RegionalPriceRow{}, false
	}

	var row assistant.RegionalPriceRow
	row.RegionCode = spec.Code
	row.RegionName = spec.Name
	if entry.Data.IsFree {
		row.IsFree = true
		row.FinalDisplay = "免费开玩 (Free to Play)"
		row.InitialDisplay = "免费"
	} else if po := entry.Data.PriceOverview; po != nil && po.Currency != "" {
		row.Currency = po.Currency
		row.InitialMinor = po.Initial
		row.FinalMinor = po.Final
		row.DiscountPercent = po.DiscountPercent
		row.FinalDisplay = firstNonEmpty(po.FinalFormatted, formatMinorPrice(po.Currency, po.Final))
		row.InitialDisplay = firstNonEmpty(po.InitialFormatted, formatMinorPrice(po.Currency, po.Initial))
	} else {
		return assistant.RegionalPriceRow{}, false
	}

	if c.cache != nil {
		if raw, mErr := json.Marshal(row); mErr == nil {
			c.cache.Set(ctx, cacheKey, string(raw), c.priceTTL)
		}
	}
	return row, true
}

func (c *Client) doGET(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", steamClientUserAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cookie", "birthtime=631152001; wants_mature_content=1")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("steam HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxSteamBodyBytes))
}

func selectTargetRegions(base []RegionSpec, hint string) []RegionSpec {
	if len(base) == 0 {
		base = defaultRegions
	}
	out := make([]RegionSpec, 0, len(base)+2)
	seen := make(map[string]bool, len(base)+2)
	for _, r := range base {
		out = append(out, r)
		seen[r.Code] = true
	}
	lower := strings.ToLower(hint)
	addedExtra := 0
	for _, item := range optionalRegionHints {
		if seen[item.spec.Code] {
			continue
		}
		for _, kw := range item.keywords {
			if strings.Contains(lower, kw) {
				out = append(out, item.spec)
				seen[item.spec.Code] = true
				addedExtra++
				break
			}
		}
		if addedExtra >= 3 {
			break
		}
	}
	return out
}

func normalizeGameSearchTerm(raw string) string {
	s := strings.TrimSpace(raw)
	if start, end := strings.Index(s, "《"), strings.Index(s, "》"); start >= 0 && end > start+len("《") {
		s = s[start+len("《") : end]
	}
	replacer := strings.NewReplacer(
		"Steam", "", "steam", "", "STEAM", "",
		"国区", "", "港区", "", "美区", "", "日区", "", "台区", "", "各区", "", "各国", "", "多区", "",
		"标准版", "", "豪华版", "", "终极版", "",
		"多少钱", "", "现价", "", "售价", "", "价格", "", "对比", "", "查询", "", "查一下", "",
		"？", "", "?", "",
	)
	return strings.Join(strings.Fields(replacer.Replace(s)), " ")
}

func formatMinorPrice(currency string, minor int64) string {
	return fmt.Sprintf("%s %.2f", currency, float64(minor)/100.0)
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}

func formatMultiRegionMarkdown(q assistant.LiveGamePriceQuote) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Steam 官方商店实时多区价格（游戏：%s，AppID：%d，商店链接：%s）：\n", q.Title, q.AppID, q.StoreURL)
	if q.IsFree {
		b.WriteString("- 状态：免费开玩（Free to Play，各区均免费）")
		return b.String()
	}
	for _, r := range q.Regions {
		if r.DiscountPercent > 0 {
			fmt.Fprintf(&b, "- %s [%s]：现价 %s（原价 %s，当前折扣 -%d%%）\n", r.RegionName, r.Currency, r.FinalDisplay, r.InitialDisplay, r.DiscountPercent)
		} else {
			fmt.Fprintf(&b, "- %s [%s]：现价 %s（当前无折扣）\n", r.RegionName, r.Currency, r.FinalDisplay)
		}
	}
	return strings.TrimSpace(b.String())
}
