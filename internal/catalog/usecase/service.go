package usecase

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/catalog/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

var (
	ErrInvalidInput = errors.New("invalid catalog input")
	ErrNotFound     = errors.New("game not found")
	ErrConflict     = errors.New("catalog conflict")
	ErrForbidden    = errors.New("catalog forbidden")
)

var (
	slugPattern     = regexp.MustCompile(`^[a-z0-9-]{3,64}$`)
	codePattern     = regexp.MustCompile(`^[a-z0-9-]{2,64}$`)
	regionPattern   = regexp.MustCompile(`^[A-Z0-9-]{2,16}$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

type Store interface {
	List(context.Context, ListFilter) ([]entity.Game, error)
	ListSearchMetadata(context.Context, int64, int) ([]entity.Game, error)
	FindBySlug(context.Context, string, Pricing, int64) (entity.Game, error)
	FindDetailedBySlugs(context.Context, []string, Pricing, int64) ([]entity.Game, error)
	FindPurchaseOffer(context.Context, int64, Pricing) (entity.PurchaseOffer, error)
	Exists(context.Context, int64) (bool, error)
	OwnsEdition(context.Context, int64, int64) (bool, error)
	Save(context.Context, int64, entity.Draft) (entity.Game, error)
}

type Pricing struct{ Region, Currency string }

type ListFilter struct {
	Query    string
	BeforeID int64
	Limit    int
	Pricing  Pricing
	ViewerID int64
}

type ListInput struct {
	Query, Cursor, Region, Currency string
	Limit                           int
	ViewerID                        int64
}

type ListResult struct {
	Items      []entity.Game
	NextCursor string
}

type Service struct{ store Store }

func NewService(store Store) *Service { return &Service{store: store} }

func (s *Service) GameExists(ctx context.Context, id int64) (bool, error) {
	if id <= 0 {
		return false, nil
	}
	return s.store.Exists(ctx, id)
}

func (s *Service) OwnsEdition(ctx context.Context, userID, editionID int64) (bool, error) {
	if userID <= 0 || editionID <= 0 {
		return false, nil
	}
	return s.store.OwnsEdition(ctx, userID, editionID)
}

func (s *Service) PurchaseOffer(ctx context.Context, editionID int64, region, currency string) (entity.PurchaseOffer, error) {
	if editionID <= 0 {
		return entity.PurchaseOffer{}, ErrNotFound
	}
	pricing, err := normalizePricing(region, currency)
	if err != nil {
		return entity.PurchaseOffer{}, err
	}
	return s.store.FindPurchaseOffer(ctx, editionID, pricing)
}

func (s *Service) List(ctx context.Context, in ListInput) (ListResult, error) {
	query := strings.TrimSpace(in.Query)
	if utf8.RuneCountInString(query) > 100 {
		return ListResult{}, ErrInvalidInput
	}
	pricing, err := normalizePricing(in.Region, in.Currency)
	if err != nil {
		return ListResult{}, err
	}
	beforeID, err := decodeCursor(in.Cursor)
	if err != nil {
		return ListResult{}, ErrInvalidInput
	}
	limit := in.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return ListResult{}, ErrInvalidInput
	}
	items, err := s.store.List(ctx, ListFilter{Query: query, BeforeID: beforeID, Limit: limit + 1, Pricing: pricing, ViewerID: in.ViewerID})
	if err != nil {
		return ListResult{}, err
	}
	result := ListResult{Items: items}
	if len(items) > limit {
		result.Items = items[:limit]
		result.NextCursor = encodeCursor(items[limit-1].ID)
	}
	return result, nil
}

type DetailedSearchInput struct {
	Query        string
	Region       string
	Currency     string
	Limit        int
	ViewerID     int64
	MatchSummary bool
}

type DetailedSearchResult struct {
	Disambiguation entity.DisambiguationResult
	Items          []entity.Game
	Pricing        Pricing
}

func (s *Service) SearchDetailed(ctx context.Context, in DetailedSearchInput) (DetailedSearchResult, error) {
	query := strings.TrimSpace(in.Query)
	if utf8.RuneCountInString(query) > 100 {
		return DetailedSearchResult{}, ErrInvalidInput
	}
	pricing, err := normalizePricing(in.Region, in.Currency)
	if err != nil {
		return DetailedSearchResult{}, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 5
	}
	if limit > 10 {
		limit = 10
	}

	catalogPool, err := s.store.ListSearchMetadata(ctx, in.ViewerID, 200)
	if err != nil {
		return DetailedSearchResult{}, err
	}

	if query == "" {
		slugs := make([]string, 0, min(limit, len(catalogPool)))
		for i := 0; i < len(catalogPool) && len(slugs) < limit; i++ {
			slugs = append(slugs, catalogPool[i].Slug)
		}
		items, loadErr := s.loadDetailedGames(ctx, slugs, pricing, in.ViewerID)
		if loadErr != nil {
			return DetailedSearchResult{}, loadErr
		}
		return DetailedSearchResult{
			Disambiguation: entity.DisambiguationResult{Status: entity.DisambiguationNone},
			Items:          items,
			Pricing:        pricing,
		}, nil
	}

	disamb := entity.ResolveDisambiguation(query, catalogPool)
	slugs := make([]string, 0, min(limit, len(disamb.Candidates)))
	if disamb.Exact != nil {
		slugs = append(slugs, disamb.Exact.Slug)
	} else {
		for _, candidate := range disamb.Candidates {
			if len(slugs) >= limit {
				break
			}
			slugs = append(slugs, candidate.Game.Slug)
		}
	}
	if in.MatchSummary && len(slugs) == 0 {
		slugs = matchCatalogBySummary(query, catalogPool, limit)
	}
	items, err := s.loadDetailedGames(ctx, slugs, pricing, in.ViewerID)
	if err != nil {
		return DetailedSearchResult{}, err
	}
	bySlug := make(map[string]entity.Game, len(items))
	for _, item := range items {
		bySlug[item.Slug] = item
	}
	if disamb.Exact != nil {
		if detailed, ok := bySlug[disamb.Exact.Slug]; ok {
			copyGame := detailed
			disamb.Exact = &copyGame
		}
	}
	for i := range disamb.Candidates {
		if detailed, ok := bySlug[disamb.Candidates[i].Game.Slug]; ok {
			disamb.Candidates[i].Game = detailed
		}
	}
	return DetailedSearchResult{Disambiguation: disamb, Items: items, Pricing: pricing}, nil
}

func (s *Service) loadDetailedGames(ctx context.Context, slugs []string, pricing Pricing, viewerID int64) ([]entity.Game, error) {
	if len(slugs) == 0 {
		return []entity.Game{}, nil
	}
	return s.store.FindDetailedBySlugs(ctx, slugs, pricing, viewerID)
}

type summaryGenreGroup struct {
	queryTriggers []string
	haystackTerms []string
}

var catalogSummaryGenreGroups = []summaryGenreGroup{
	{
		queryTriggers: []string{"肉鸽", "roguelike", "roguelite", "轻度rogue", "爬塔", "地牢"},
		haystackTerms: []string{"肉鸽", "roguelike", "roguelite", "rogue", "类rogue", "随机", "牌组", "卡牌", "爬塔", "冥界", "黑帝斯", "哈迪斯", "尖塔", "小丑牌", "死亡细胞", "吸血鬼幸存者"},
	},
	{
		queryTriggers: []string{"动作", "action", "act", "格斗", "砍杀"},
		haystackTerms: []string{"动作", "action", "战斗", "格斗", "砍杀", "连招", "快节奏"},
	},
	{
		queryTriggers: []string{"魂类", "类魂", "soulslike", "souls"},
		haystackTerms: []string{"魂", "souls", "受苦", "只狼", "法环", "匹诺曹", "黑神话"},
	},
	{
		queryTriggers: []string{"rpg", "角色扮演", "arpg", "crpg", "jrpg"},
		haystackTerms: []string{"rpg", "角色扮演", "剧情", "冒险", "回合制", "博德之门", "巫师", "赛博朋克", "女神异闻录"},
	},
	{
		queryTriggers: []string{"合作", "联机", "双人", "多人", "派对", "co-op", "coop"},
		haystackTerms: []string{"合作", "联机", "双人", "多人", "派对", "好友", "co-op", "双人成行", "双影奇境", "猛兽派对", "饥荒"},
	},
	{
		queryTriggers: []string{"策略", "战略", "strategy", "卡牌", "经营", "建造", "模拟"},
		haystackTerms: []string{"策略", "战略", "卡牌", "建造", "殖民", "模拟", "自动化", "文明", "戴森球", "缺氧", "星露谷"},
	},
	{
		queryTriggers: []string{"生存", "survival", "沙盒", "开放世界", "open world"},
		haystackTerms: []string{"生存", "沙盒", "开放世界", "探索", "建造", "帕鲁", "泰拉瑞亚", "饥荒"},
	},
	{
		queryTriggers: []string{"射击", "fps", "tps", "吃鸡", "枪战"},
		haystackTerms: []string{"射击", "枪战", "战术", "fps", "apex", "反恐精英", "绝地求生", "绝地潜兵"},
	},
}

func matchCatalogBySummary(query string, pool []entity.Game, limit int) []string {
	if limit <= 0 || len(pool) == 0 {
		return nil
	}
	lowerQ := strings.ToLower(strings.TrimSpace(query))

	var activeGroups []summaryGenreGroup
	for _, g := range catalogSummaryGenreGroups {
		for _, trig := range g.queryTriggers {
			if containsCatalogToken(lowerQ, trig) {
				activeGroups = append(activeGroups, g)
				break
			}
		}
	}

	var wantPlatforms []string
	for _, p := range []struct {
		trig string
		code string
	}{
		{"pc", "pc"}, {"电脑", "pc"}, {"steam", "pc"},
		{"switch", "switch"}, {"ns", "switch"}, {"任天堂", "switch"},
		{"ps5", "ps5"}, {"playstation", "ps5"},
		{"xbox", "xbox"},
	} {
		if containsCatalogToken(lowerQ, p.trig) {
			wantPlatforms = append(wantPlatforms, p.code)
		}
	}

	type scored struct {
		slug  string
		score int
	}
	var matches []scored
	for _, game := range pool {
		haystack := strings.ToLower(game.Name + " " + game.Slug + " " + game.Summary + " " + strings.Join(game.Aliases, " "))
		score := 0
		genreMatched := false
		for _, g := range activeGroups {
			for _, term := range g.haystackTerms {
				if strings.Contains(haystack, term) {
					score += 5
					genreMatched = true
					break
				}
			}
		}
		if len(activeGroups) > 0 && !genreMatched {
			continue
		}
		for _, wp := range wantPlatforms {
			for _, gp := range game.Platforms {
				if strings.EqualFold(gp, wp) {
					score += 2
					break
				}
			}
		}
		if len(activeGroups) == 0 {
			// Broad genre-less recommendation query (e.g. "推荐便宜游戏"): include catalog games
			// so EvaluateCatalogCandidates can apply deterministic budget/platform constraints.
			score += 1
		}
		if score > 0 {
			matches = append(matches, scored{slug: game.Slug, score: score})
		}
	}

	// Stable descending sort by score.
	for i := 1; i < len(matches); i++ {
		for j := i; j > 0 && matches[j].score > matches[j-1].score; j-- {
			matches[j], matches[j-1] = matches[j-1], matches[j]
		}
	}
	slugs := make([]string, 0, min(limit, len(matches)))
	for _, m := range matches {
		if len(slugs) >= limit {
			break
		}
		slugs = append(slugs, m.slug)
	}
	return slugs
}

func (s *Service) Get(ctx context.Context, slug, region, currency string, viewerID int64) (entity.Game, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if !slugPattern.MatchString(slug) {
		return entity.Game{}, ErrNotFound
	}
	pricing, err := normalizePricing(region, currency)
	if err != nil {
		return entity.Game{}, err
	}
	return s.store.FindBySlug(ctx, slug, pricing, viewerID)
}

func (s *Service) Create(ctx context.Context, principal auth.Principal, draft entity.Draft) (entity.Game, error) {
	if !principal.IsAdmin() {
		return entity.Game{}, ErrForbidden
	}
	if err := validateDraft(&draft); err != nil {
		return entity.Game{}, err
	}
	return s.store.Save(ctx, 0, draft)
}

func (s *Service) Update(ctx context.Context, principal auth.Principal, id int64, draft entity.Draft) (entity.Game, error) {
	if !principal.IsAdmin() {
		return entity.Game{}, ErrForbidden
	}
	if id <= 0 {
		return entity.Game{}, ErrNotFound
	}
	if err := validateDraft(&draft); err != nil {
		return entity.Game{}, err
	}
	return s.store.Save(ctx, id, draft)
}

func validateDraft(draft *entity.Draft) error {
	draft.Slug = strings.ToLower(strings.TrimSpace(draft.Slug))
	draft.Name = strings.TrimSpace(draft.Name)
	draft.Summary = strings.TrimSpace(draft.Summary)
	draft.Description = strings.TrimSpace(draft.Description)
	draft.Developer = strings.TrimSpace(draft.Developer)
	draft.Publisher = strings.TrimSpace(draft.Publisher)
	draft.CoverURL = strings.TrimSpace(draft.CoverURL)
	if !slugPattern.MatchString(draft.Slug) || utf8.RuneCountInString(draft.Name) < 1 || utf8.RuneCountInString(draft.Name) > 160 || utf8.RuneCountInString(draft.Summary) > 500 || utf8.RuneCountInString(draft.Description) > 20000 || utf8.RuneCountInString(draft.Developer) > 160 || utf8.RuneCountInString(draft.Publisher) > 160 {
		return ErrInvalidInput
	}
	if draft.CoverURL != "" {
		parsed, err := url.ParseRequestURI(draft.CoverURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return ErrInvalidInput
		}
	}
	editionCodes := map[string]bool{}
	for i := range draft.Editions {
		edition := &draft.Editions[i]
		edition.Code = strings.ToLower(strings.TrimSpace(edition.Code))
		edition.Name = strings.TrimSpace(edition.Name)
		edition.Description = strings.TrimSpace(edition.Description)
		if !codePattern.MatchString(edition.Code) || editionCodes[edition.Code] || edition.Name == "" || utf8.RuneCountInString(edition.Name) > 160 {
			return ErrInvalidInput
		}
		editionCodes[edition.Code] = true
		priceKeys := map[string]bool{}
		for j := range edition.Prices {
			price := &edition.Prices[j]
			price.Region = strings.ToUpper(strings.TrimSpace(price.Region))
			price.Currency = strings.ToUpper(strings.TrimSpace(price.Currency))
			key := price.Region + "\x00" + price.Currency
			if !regionPattern.MatchString(price.Region) || !currencyPattern.MatchString(price.Currency) || price.AmountMinor < 0 || priceKeys[key] {
				return ErrInvalidInput
			}
			priceKeys[key] = true
		}
	}
	return nil
}

func containsCatalogToken(lower, token string) bool {
	if token == "" {
		return false
	}
	asciiOnly := true
	for i := 0; i < len(token); i++ {
		if token[i] >= 0x80 {
			asciiOnly = false
			break
		}
	}
	if !asciiOnly {
		return strings.Contains(lower, token)
	}
	start := 0
	for {
		idx := strings.Index(lower[start:], token)
		if idx < 0 {
			return false
		}
		pos := start + idx
		end := pos + len(token)
		leftOK := pos == 0 || !isCatalogASCIIAlphaNum(lower[pos-1])
		rightOK := end == len(lower) || !isCatalogASCIIAlphaNum(lower[end])
		if leftOK && rightOK {
			return true
		}
		start = pos + 1
	}
}

func isCatalogASCIIAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func normalizePricing(region, currency string) (Pricing, error) {
	region = strings.ToUpper(strings.TrimSpace(region))
	if region == "" {
		region = "GLOBAL"
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		currency = "USD"
	}
	if !regionPattern.MatchString(region) || !currencyPattern.MatchString(currency) {
		return Pricing{}, ErrInvalidInput
	}
	return Pricing{Region: region, Currency: currency}, nil
}

func decodeCursor(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(string(decoded), 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrInvalidInput
	}
	return id, nil
}

func encodeCursor(id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(id, 10)))
}
