package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/account/repository/password"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	communityentity "github.com/red060324/XiaoLanHe/internal/community/entity"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	"github.com/red060324/XiaoLanHe/internal/config"
	"github.com/red060324/XiaoLanHe/internal/ingestion/steam"
	"github.com/red060324/XiaoLanHe/internal/storage"
)

type demoAuthorSpec struct {
	Handle      string
	DisplayName string
}

var demoAuthors = []demoAuthorSpec{
	{Handle: "demo_steam_news", DisplayName: "Steam 官方速递"},
	{Handle: "demo_player_k", DisplayName: "老K游戏笔记"},
	{Handle: "demo_player_m", DisplayName: "像素漫游者"},
	{Handle: "demo_player_y", DisplayName: "手柄党阿鱼"},
	{Handle: "demo_player_z", DisplayName: "全成就猎人"},
	{Handle: "demo_player_s", DisplayName: "独游鉴赏家"},
}

type importStats struct {
	GamesMatched int `json:"gamesMatched"`
	Imported     int `json:"imported"`
	Skipped      int `json:"skipped"`
	Failed       int `json:"failed"`
}

type demoUserEnsurer interface {
	EnsureDemoUser(ctx context.Context, username, displayName, passwordHash string) (int64, error)
}

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdin, os.Stdout))
}

func runCLI(args []string, stdin io.Reader, stdout io.Writer) int {
	fs := flag.NewFlagSet("ingest-community", flag.ContinueOnError)
	var (
		exportPath     = fs.String("export", "", "export fetched Steam community reviews/news JSON to path (use '-' for stdout)")
		importPath     = fs.String("import", "", "import Steam community seeds JSON from path (use '-' for stdin) into PostgreSQL")
		statusFlag     = fs.String("status", string(communityentity.StatusHidden), "initial moderation status for imported posts (hidden|published)")
		appIDsFlag     = fs.String("appids", "", "optional comma-separated Steam AppIDs overriding the default 45-game roster")
		reviewsPerGame = fs.Int("reviews-per-game", 2, "maximum top-rated Chinese player reviews per game")
		newsPerGame    = fs.Int("news-per-game", 1, "maximum official Steam announcements per game")
		pace           = fs.Duration("pace", 600*time.Millisecond, "polite delay between Steam requests during --export")
		steamTimeout   = fs.Duration("steam-timeout", 20*time.Second, "per-request Steam HTTP timeout")
	)
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if strings.TrimSpace(*exportPath) == "" && strings.TrimSpace(*importPath) == "" {
		slog.Error("either --export or --import is required")
		return 2
	}

	targetStatus, err := parseImportStatus(*statusFlag)
	if err != nil {
		slog.Error("invalid --status", "status", *statusFlag, "error", err)
		return 2
	}

	ctx := context.Background()

	if strings.TrimSpace(*exportPath) != "" {
		roster, err := resolveRoster(*appIDsFlag)
		if err != nil {
			slog.Error("invalid --appids", "error", err)
			return 2
		}
		client := steam.NewClient(steam.ClientConfig{
			Timeout:    *steamTimeout,
			MaxRetries: 2,
		})
		bundle, err := exportCommunityBundle(ctx, client, roster, *reviewsPerGame, *newsPerGame, *pace)
		if err != nil {
			slog.Error("export community bundle failed", "error", err)
			return 1
		}
		if err := writeExportBundle(*exportPath, bundle); err != nil {
			slog.Error("write export bundle failed", "error", err)
			return 1
		}
		slog.Info("steam community export completed", "games", bundle.GamesCount, "posts", len(bundle.Posts), "path", *exportPath)
		if strings.TrimSpace(*importPath) == "" {
			return 0
		}
	}

	bundle, err := readImportBundle(*importPath, stdin)
	if err != nil {
		slog.Error("read import bundle failed", "error", err)
		return 1
	}

	databaseURL := strings.TrimSpace(os.Getenv("XLH_DATABASE_URL"))
	if databaseURL == "" {
		slog.Error("XLH_DATABASE_URL is required for --import")
		return 1
	}
	dbCfg, err := config.LoadDatabaseConfig()
	if err != nil {
		slog.Error("load database config failed", "error", err)
		return 1
	}
	dbCfg.MaxOpenConnections = 4
	dbCfg.MaxIdleConnections = 2

	openCtx, openCancel := context.WithTimeout(ctx, 30*time.Second)
	stores, err := storage.Open(openCtx, databaseURL, dbCfg)
	openCancel()
	if err != nil {
		slog.Error("open storage failed", "error", err)
		return 1
	}
	defer stores.Close()

	migCtx, migCancel := context.WithTimeout(ctx, 30*time.Second)
	err = stores.Migrate(migCtx)
	migCancel()
	if err != nil {
		slog.Error("migrate database failed", "error", err)
		return 1
	}

	stats, err := importCommunityBundle(ctx, stores, stores.Catalog, stores.Community, bundle, targetStatus)
	if err != nil {
		slog.Error("import community bundle failed", "error", err)
		return 1
	}
	encoded, _ := json.MarshalIndent(stats, "", "  ")
	_, _ = fmt.Fprintln(stdout, string(encoded))
	return 0
}

func parseImportStatus(raw string) (communityentity.Status, error) {
	status, err := communityentity.ParseModerationStatus(raw)
	if err != nil {
		return "", fmt.Errorf("status must be 'hidden' or 'published': %w", err)
	}
	return status, nil
}

func resolveRoster(raw string) ([]steam.RosterEntry, error) {
	roster := steam.DefaultRoster()
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return roster, nil
	}
	byAppID := make(map[int]steam.RosterEntry, len(roster))
	for _, entry := range roster {
		byAppID[entry.AppID] = entry
	}
	var out []steam.RosterEntry
	for _, part := range strings.Split(trimmed, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		appID, err := strconv.Atoi(part)
		if err != nil || appID <= 0 {
			return nil, fmt.Errorf("invalid appid %q", part)
		}
		if entry, ok := byAppID[appID]; ok {
			out = append(out, entry)
		} else {
			out = append(out, steam.RosterEntry{AppID: appID, Slug: fmt.Sprintf("steam-%d", appID)})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid appids")
	}
	return out, nil
}

func exportCommunityBundle(
	ctx context.Context,
	client *steam.Client,
	roster []steam.RosterEntry,
	reviewsPerGame int,
	newsPerGame int,
	pace time.Duration,
) (steam.CommunityExportBundle, error) {
	bundle := steam.CommunityExportBundle{
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Posts:      make([]steam.CommunityPostSeed, 0, len(roster)*(reviewsPerGame+newsPerGame)),
	}
	for i, entry := range roster {
		if i > 0 && pace > 0 {
			select {
			case <-ctx.Done():
				return bundle, ctx.Err()
			case <-time.After(pace):
			}
		}
		fetchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		gameName := ""
		if len(entry.ExtraAliases) > 0 {
			gameName = entry.ExtraAliases[0]
		}
		if g, err := client.FetchGameBundle(fetchCtx, entry, false, 0); err == nil && strings.TrimSpace(g.Game.Name) != "" {
			gameName = g.Game.Name
		}
		seeds, err := client.FetchCommunityBundle(fetchCtx, entry, gameName, reviewsPerGame, newsPerGame)
		cancel()
		if err != nil {
			slog.Warn("skipping game during community export", "appid", entry.AppID, "slug", entry.Slug, "error", err)
			continue
		}
		bundle.GamesCount++
		bundle.Posts = append(bundle.Posts, seeds...)
		slog.Info("exported steam community seeds", "index", i+1, "total", len(roster), "slug", entry.Slug, "posts", len(seeds))
	}
	if len(bundle.Posts) == 0 {
		return bundle, fmt.Errorf("exported 0 community posts across %d games", len(roster))
	}
	return bundle, nil
}

func writeExportBundle(path string, bundle steam.CommunityExportBundle) error {
	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return err
	}
	if strings.TrimSpace(path) == "-" {
		_, err = os.Stdout.Write(append(raw, '\n'))
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

func readImportBundle(path string, stdin io.Reader) (steam.CommunityExportBundle, error) {
	var (
		raw []byte
		err error
	)
	if strings.TrimSpace(path) == "-" {
		raw, err = io.ReadAll(io.LimitReader(stdin, 32<<20))
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return steam.CommunityExportBundle{}, err
	}
	var bundle steam.CommunityExportBundle
	if err := json.Unmarshal(raw, &bundle); err != nil {
		return steam.CommunityExportBundle{}, fmt.Errorf("decode community bundle JSON: %w", err)
	}
	return bundle, nil
}

func importCommunityBundle(
	ctx context.Context,
	users demoUserEnsurer,
	catalogStore catalog.Store,
	communityStore community.Store,
	bundle steam.CommunityExportBundle,
	targetStatus communityentity.Status,
) (importStats, error) {
	return importCommunityBundleWithHasher(ctx, users, catalogStore, communityStore, bundle, targetStatus, (password.Bcrypt{}).Hash)
}

func importCommunityBundleWithHasher(
	ctx context.Context,
	users demoUserEnsurer,
	catalogStore catalog.Store,
	communityStore community.Store,
	bundle steam.CommunityExportBundle,
	targetStatus communityentity.Status,
	hashPassword func(string) (string, error),
) (importStats, error) {
	status, err := parseImportStatus(string(targetStatus))
	if err != nil {
		return importStats{}, err
	}
	importStore, ok := communityStore.(community.ImportStore)
	if !ok {
		return importStats{}, fmt.Errorf("community store does not implement ImportStore")
	}

	// 1. Ensure dedicated non-admin demo authors referenced by this bundle (with fallback demo_player_k).
	neededHandles := make(map[string]bool)
	for _, seed := range bundle.Posts {
		if h := strings.TrimSpace(seed.AuthorHandle); h != "" {
			neededHandles[h] = true
		} else {
			neededHandles["demo_player_k"] = true
		}
	}
	if len(bundle.Posts) > 0 {
		neededHandles["demo_player_k"] = true
	}
	authorIDs := make(map[string]int64, len(neededHandles))
	for _, spec := range demoAuthors {
		if !neededHandles[spec.Handle] {
			continue
		}
		randomSecret, randErr := randomHex(24)
		if randErr != nil {
			return importStats{}, fmt.Errorf("generate demo password for %s: %w", spec.Handle, randErr)
		}
		hash, err := hashPassword(randomSecret)
		if err != nil {
			return importStats{}, fmt.Errorf("hash demo password for %s: %w", spec.Handle, err)
		}
		id, err := users.EnsureDemoUser(ctx, spec.Handle, spec.DisplayName, hash)
		if err != nil {
			return importStats{}, err
		}
		authorIDs[spec.Handle] = id
	}

	// 2. Load catalog games by slug and enabled official channels by lowercase name.
	games, err := catalogStore.ListSearchMetadata(ctx, 0, 500)
	if err != nil {
		return importStats{}, fmt.Errorf("list catalog games: %w", err)
	}
	gameIDBySlug := make(map[string]int64, len(games))
	for _, g := range games {
		gameIDBySlug[strings.ToLower(strings.TrimSpace(g.Slug))] = g.ID
	}

	channels, err := communityStore.Channels(ctx, community.ChannelFilter{View: "all", Limit: 500})
	if err != nil {
		return importStats{}, fmt.Errorf("list official channels: %w", err)
	}
	officialKeyByName := make(map[string]string, len(channels))
	for _, ch := range channels {
		if ch.Kind == "official" && ch.Enabled {
			officialKeyByName[strings.ToLower(strings.TrimSpace(ch.Name))] = ch.Key
		}
	}

	// 3. Import posts with non-deleted source_ref + (game_id, lower(title)) deduplication.
	var stats importStats
	matchedGames := make(map[int64]bool)
	existingRefs := make(map[string]bool)
	refsLoaded := false
	existingTitlesByGame := make(map[int64]map[string]bool)

	for _, seed := range bundle.Posts {
		gameID, ok := gameIDBySlug[strings.ToLower(strings.TrimSpace(seed.GameSlug))]
		if !ok || gameID <= 0 {
			stats.Skipped++
			continue
		}
		matchedGames[gameID] = true

		titles, loaded := existingTitlesByGame[gameID]
		if !loaded {
			refs, gameTitles, dedupErr := importStore.ListImportDedupKeys(ctx, gameID)
			if dedupErr != nil {
				return stats, fmt.Errorf("load import dedup keys for game %d: %w", gameID, dedupErr)
			}
			if !refsLoaded {
				for ref := range refs {
					existingRefs[ref] = true
				}
				refsLoaded = true
			}
			titles = gameTitles
			existingTitlesByGame[gameID] = titles
		}

		channelKeys := []string{communityentity.GameKey(gameID)}
		if offName := strings.ToLower(strings.TrimSpace(seed.OfficialChannel)); offName != "" {
			if offKey, found := officialKeyByName[offName]; found && len(channelKeys) < 2 {
				channelKeys = append(channelKeys, offKey)
			}
		}

		draft := communityentity.PostDraft{
			ChannelKeys:   channelKeys,
			GameSpecified: true,
			GameID:        gameID,
			Title:         seed.Title,
			Content:       seed.Content,
			Topics:        seed.Topics,
		}
		normalized, normErr := draft.Normalize()
		if normErr != nil {
			stats.Failed++
			slog.Warn("skipping invalid community seed draft", "slug", seed.GameSlug, "title", seed.Title, "error", normErr)
			continue
		}

		meta, metaErr := buildImportMeta(seed, status)
		if metaErr != nil {
			stats.Failed++
			slog.Warn("skipping invalid community seed attribution", "slug", seed.GameSlug, "title", seed.Title, "error", metaErr)
			continue
		}

		titleKey := strings.ToLower(strings.TrimSpace(normalized.Title))
		if meta.SourceRef != "" && existingRefs[meta.SourceRef] {
			stats.Skipped++
			continue
		}
		if titles[titleKey] {
			stats.Skipped++
			continue
		}

		authorID := authorIDs[seed.AuthorHandle]
		if authorID <= 0 {
			authorID = authorIDs["demo_player_k"]
		}
		if _, createErr := importStore.CreateImportedPost(ctx, authorID, normalized, meta); createErr != nil {
			if errors.Is(createErr, community.ErrConflict) {
				if meta.SourceRef != "" {
					existingRefs[meta.SourceRef] = true
				}
				stats.Skipped++
				continue
			}
			stats.Failed++
			slog.Warn("create community post failed", "slug", seed.GameSlug, "title", normalized.Title, "error", createErr)
			continue
		}
		if meta.SourceRef != "" {
			existingRefs[meta.SourceRef] = true
		}
		titles[titleKey] = true
		stats.Imported++
	}
	stats.GamesMatched = len(matchedGames)
	return stats, nil
}

func buildImportMeta(seed steam.CommunityPostSeed, status communityentity.Status) (communityentity.ImportPostMeta, error) {
	origin := communityentity.ContentOrigin(strings.TrimSpace(seed.ContentOrigin))
	sourceName := strings.TrimSpace(seed.SourceName)
	if origin == "" {
		switch strings.ToLower(strings.TrimSpace(seed.SourceKind)) {
		case "review":
			origin = communityentity.OriginRepost
		case "news":
			origin = communityentity.OriginOfficialNotice
		default:
			origin = communityentity.OriginOriginal
		}
	}
	if sourceName == "" {
		switch origin {
		case communityentity.OriginRepost:
			sourceName = "Steam 玩家原评"
		case communityentity.OriginOfficialNotice:
			sourceName = "Steam 游戏方公告"
		}
	}
	var pubDate *string
	if trimmed := strings.TrimSpace(seed.SourcePublishedAt); trimmed != "" {
		pubDate = &trimmed
	}
	meta := communityentity.ImportPostMeta{
		Status:    status,
		Summary:   seed.Summary,
		SourceRef: seed.SourceRef,
		Attribution: communityentity.PostAttribution{
			ContentOrigin:     origin,
			SourceName:        sourceName,
			SourceURL:         seed.SourceURL,
			SourcePublishedAt: pubDate,
		},
	}
	return meta.Normalize()
}

func randomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
