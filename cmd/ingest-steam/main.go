package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/config"
	"github.com/red060324/XiaoLanHe/internal/ingestion/steam"
	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledgefactory "github.com/red060324/XiaoLanHe/internal/knowledge/providerfactory"
	knowledgelightrag "github.com/red060324/XiaoLanHe/internal/knowledge/repository/lightrag"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	"github.com/red060324/XiaoLanHe/internal/storage"
)

func main() {
	var (
		appIDsFlag       = flag.String("appids", "", "optional comma-separated Steam AppIDs overriding the default curated roster")
		catalogOnly      = flag.Bool("catalog-only", false, "synchronize PostgreSQL game catalog only, skipping LightRAG knowledge ingestion")
		withKnowledge    = flag.Bool("with-knowledge", false, "ingest structured guide and official patch-note documents into LightRAG for knowledge-tier games (disabled by default to avoid polluting the game knowledge graph with Steam hardware specs)")
		allKnowledge     = flag.Bool("all-knowledge", false, "ingest LightRAG documents for every selected AppID rather than only KnowledgeTier entries")
		newsPerGame      = flag.Int("news-per-game", 1, "maximum official Steam announcements/patch notes to ingest per knowledge-tier game")
		pace             = flag.Duration("pace", 1200*time.Millisecond, "polite delay between Steam API games")
		steamTimeout     = flag.Duration("steam-timeout", 20*time.Second, "per-request Steam HTTP timeout")
		waitLightRAG     = flag.Bool("wait-lightrag", true, "wait for single-worker LightRAG track completion between documents")
		lightragWaitTime = flag.Duration("lightrag-wait-timeout", 180*time.Second, "maximum wait per LightRAG document track")
	)
	flag.Parse()

	databaseURL := strings.TrimSpace(os.Getenv("XLH_DATABASE_URL"))
	if databaseURL == "" {
		slog.Error("XLH_DATABASE_URL is required")
		os.Exit(1)
	}
	dbCfg, err := config.LoadDatabaseConfig()
	if err != nil {
		slog.Error("load database config", "error", err)
		os.Exit(1)
	}
	dbCfg.MaxOpenConnections = 4
	dbCfg.MaxIdleConnections = 2

	rootCtx := context.Background()
	openCtx, openCancel := context.WithTimeout(rootCtx, 30*time.Second)
	stores, err := storage.Open(openCtx, databaseURL, dbCfg)
	openCancel()
	if err != nil {
		slog.Error("open storage", "error", err)
		os.Exit(1)
	}
	defer stores.Close()

	migCtx, migCancel := context.WithTimeout(rootCtx, 30*time.Second)
	err = stores.Migrate(migCtx)
	migCancel()
	if err != nil {
		slog.Error("migrate database", "error", err)
		os.Exit(1)
	}

	enableKnowledge := *withKnowledge && !*catalogOnly
	var knowledgeSvc *knowledgeuc.Service
	if enableKnowledge {
		svc, shutdownKnowledge, err := buildKnowledgeService(rootCtx, stores.KnowledgeTruth)
		if err != nil {
			slog.Error("initialize knowledge service", "error", err)
			os.Exit(1)
		}
		defer shutdownKnowledge()
		knowledgeSvc = svc
	}

	roster, err := resolveRoster(*appIDsFlag, *allKnowledge)
	if err != nil {
		slog.Error("invalid --appids", "error", err)
		os.Exit(1)
	}

	steamClient := steam.NewClient(steam.ClientConfig{
		Timeout:    *steamTimeout,
		MaxRetries: 2,
	})
	principal := auth.Principal{
		UserID:      1,
		Username:    "ingest-steam",
		DisplayName: "Steam Catalog Ingestor",
		Role:        auth.RoleAdmin,
	}

	var (
		gamesSynced   int
		gamesFailed   int
		docsProcessed int
		docsReplayed  int
		docsFailed    int
	)

	slog.Info("starting Steam catalog & knowledge ingestion",
		"games_target", len(roster),
		"knowledge_enabled", enableKnowledge,
		"news_per_game", *newsPerGame,
	)

	for idx, entry := range roster {
		if idx > 0 && *pace > 0 {
			time.Sleep(*pace)
		}
		wantDocs := enableKnowledge && (entry.KnowledgeTier || *allKnowledge)
		fetchCtx, fetchCancel := context.WithTimeout(rootCtx, 60*time.Second)
		bundle, err := steamClient.FetchGameBundle(fetchCtx, entry, wantDocs, *newsPerGame)
		fetchCancel()
		if err != nil {
			gamesFailed++
			slog.Warn("skip Steam game after fetch error", "appid", entry.AppID, "slug", entry.Slug, "error", err)
			continue
		}

		seedPrices := make([]storage.CatalogSeedPrice, 0, len(bundle.Game.Prices))
		for _, p := range bundle.Game.Prices {
			seedPrices = append(seedPrices, storage.CatalogSeedPrice{
				RegionCode:  p.RegionCode,
				Currency:    p.Currency,
				AmountMinor: p.AmountMinor,
			})
		}
		upsertCtx, upsertCancel := context.WithTimeout(rootCtx, 15*time.Second)
		gameID, err := stores.UpsertCatalogGame(upsertCtx, storage.CatalogSeedGame{
			Slug:               bundle.Game.Slug,
			Name:               bundle.Game.Name,
			Summary:            bundle.Game.Summary,
			Description:        bundle.Game.Description,
			Developer:          bundle.Game.Developer,
			Publisher:          bundle.Game.Publisher,
			ReleaseDate:        bundle.Game.ReleaseDate,
			CoverURL:           bundle.Game.CoverURL,
			Platforms:          bundle.Game.Platforms,
			Aliases:            bundle.Game.Aliases,
			EditionCode:        bundle.Game.EditionCode,
			EditionName:        bundle.Game.EditionName,
			EditionDescription: bundle.Game.EditionDescription,
			Prices:             seedPrices,
		})
		upsertCancel()
		if err != nil {
			gamesFailed++
			slog.Warn("upsert catalog game failed", "appid", entry.AppID, "slug", bundle.Game.Slug, "error", err)
			continue
		}
		gamesSynced++
		slog.Info("synced catalog game",
			"progress", fmt.Sprintf("%d/%d", idx+1, len(roster)),
			"game_id", gameID,
			"appid", bundle.Game.AppID,
			"slug", bundle.Game.Slug,
			"name", bundle.Game.Name,
			"prices", len(seedPrices),
			"knowledge_docs", len(bundle.Knowledge),
		)

		if !wantDocs || knowledgeSvc == nil {
			continue
		}
		for _, draft := range bundle.Knowledge {
			replayed, err := submitAndAwaitDocument(rootCtx, knowledgeSvc, principal, draft, *waitLightRAG, *lightragWaitTime)
			if err != nil {
				docsFailed++
				slog.Warn("ingest knowledge document failed", "slug", bundle.Game.Slug, "title", draft.Title, "error", err)
				continue
			}
			if replayed {
				docsReplayed++
			} else {
				docsProcessed++
			}
		}
	}

	slog.Info("Steam ingestion finished",
		"games_synced", gamesSynced,
		"games_failed", gamesFailed,
		"docs_processed", docsProcessed,
		"docs_replayed", docsReplayed,
		"docs_failed", docsFailed,
	)
	if gamesSynced == 0 {
		os.Exit(1)
	}
}

func resolveRoster(appIDsCSV string, forceKnowledge bool) ([]steam.RosterEntry, error) {
	defaults := steam.DefaultRoster()
	byAppID := make(map[int]steam.RosterEntry, len(defaults))
	for _, item := range defaults {
		if forceKnowledge {
			item.KnowledgeTier = true
		}
		byAppID[item.AppID] = item
	}
	trimmed := strings.TrimSpace(appIDsCSV)
	if trimmed == "" {
		return defaults, nil
	}
	parts := strings.Split(trimmed, ",")
	out := make([]steam.RosterEntry, 0, len(parts))
	for _, p := range parts {
		id, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("invalid AppID %q", p)
		}
		if existing, ok := byAppID[id]; ok {
			out = append(out, existing)
		} else {
			out = append(out, steam.RosterEntry{AppID: id, KnowledgeTier: true})
		}
	}
	return out, nil
}

func buildKnowledgeService(ctx context.Context, truthStore knowledgeuc.TruthStore) (*knowledgeuc.Service, func(), error) {
	envStr := func(key, fallback string) string {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
		return fallback
	}
	providerName := strings.ToLower(strings.TrimSpace(envStr("XLH_KNOWLEDGE_PROVIDER", "lightrag")))
	if providerName == "graphiti" {
		built, err := knowledgefactory.Build(config.AdvancedAIConfig{
			KnowledgeProvider: "graphiti",
			Graphiti: config.GraphitiConfig{
				BaseURL:       envStr("XLH_GRAPHITI_BASE_URL", "http://graphiti:9622"),
				APIKey:        strings.TrimSpace(os.Getenv("XLH_GRAPHITI_API_KEY")),
				AllowInsecure: true,
				Timeout:       30 * time.Second,
				QueryTimeout:  15 * time.Second,
				IngestTimeout: 180 * time.Second,
			},
		}, truthStore)
		if err != nil {
			return nil, func() {}, err
		}
		svc := knowledgeuc.NewService(built.Provider)
		readyCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := svc.Ready(readyCtx); err != nil {
			_ = built.Shutdown(context.Background())
			return nil, func() {}, fmt.Errorf("Graphiti not ready: %w", err)
		}
		shutdown := func() {
			sCtx, sCancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer sCancel()
			_ = built.Shutdown(sCtx)
		}
		return svc, shutdown, nil
	}
	if providerName != "lightrag" {
		return nil, func() {}, fmt.Errorf("unsupported XLH_KNOWLEDGE_PROVIDER %q", providerName)
	}
	baseURL := strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_BASE_URL"))
	apiKey := strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_API_KEY"))
	if baseURL == "" || apiKey == "" {
		return nil, func() {}, fmt.Errorf("XLH_LIGHTRAG_BASE_URL and XLH_LIGHTRAG_API_KEY are required when --with-knowledge is enabled")
	}
	allowInsecure := true
	if raw := strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_ALLOW_INSECURE")); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			allowInsecure = parsed
		}
	}
	workers := 0
	if raw := strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_EXPECTED_WORKERS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			workers = parsed
		}
	}
	client, err := knowledgelightrag.NewClient(knowledgelightrag.Config{
		BaseURL:             baseURL,
		APIKey:              apiKey,
		Workspace:           envStr("XLH_LIGHTRAG_WORKSPACE", "xiaolanhe_v1"),
		WorkingDirectory:    envStr("XLH_LIGHTRAG_WORKING_DIR", "/app/data/rag_storage"),
		CoreVersion:         os.Getenv("XLH_LIGHTRAG_CORE_VERSION"),
		APIVersion:          os.Getenv("XLH_LIGHTRAG_API_VERSION"),
		KVStorage:           envStr("XLH_LIGHTRAG_KV_STORAGE", "PGKVStorage"),
		VectorStorage:       envStr("XLH_LIGHTRAG_VECTOR_STORAGE", "PGVectorStorage"),
		GraphStorage:        envStr("XLH_LIGHTRAG_GRAPH_STORAGE", "PGGraphStorage"),
		DocStatusStorage:    envStr("XLH_LIGHTRAG_DOC_STATUS_STORAGE", "PGDocStatusStorage"),
		ExpectedWorkers:     workers,
		FenceMode:           envStr("XLH_LIGHTRAG_FENCE_MODE", "none"),
		FencePath:           os.Getenv("XLH_LIGHTRAG_REBUILD_FENCE_DIR"),
		FenceGeneration:     os.Getenv("XLH_LIGHTRAG_DEPLOYMENT_GENERATION"),
		FenceContractSHA256: os.Getenv("XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256"),
		AllowInsecure:       allowInsecure,
		Timeout:             30 * time.Second,
	})
	if err != nil {
		return nil, func() {}, err
	}
	svc := knowledgeuc.NewService(client)
	readyCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := svc.Ready(readyCtx); err != nil {
		return nil, func() {}, fmt.Errorf("LightRAG not ready: %w", err)
	}
	return svc, func() {}, nil
}

func submitAndAwaitDocument(
	ctx context.Context,
	svc *knowledgeuc.Service,
	principal auth.Principal,
	draft knowledgeentity.DocumentDraft,
	wait bool,
	waitTimeout time.Duration,
) (bool, error) {
	createCtx, createCancel := context.WithTimeout(ctx, 30*time.Second)
	accepted, err := svc.Create(createCtx, principal, draft)
	createCancel()
	if err != nil {
		return false, err
	}
	if accepted.Replayed || !wait || strings.TrimSpace(accepted.TrackID) == "" {
		slog.Info("knowledge document accepted", "source_key", accepted.SourceKey, "replayed", accepted.Replayed, "title", draft.Title)
		return accepted.Replayed, nil
	}

	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		time.Sleep(2500 * time.Millisecond)
		trackCtx, trackCancel := context.WithTimeout(ctx, 15*time.Second)
		track, err := svc.Track(trackCtx, principal, accepted.TrackID)
		trackCancel()
		if err != nil {
			continue
		}
		if track.TotalCount == 0 {
			continue
		}
		processed := track.StatusCounts["PROCESSED"] + track.StatusCounts["processed"]
		failed := track.StatusCounts["FAILED"] + track.StatusCounts["failed"]
		if failed > 0 {
			return false, fmt.Errorf("track %s reported %d failed document(s)", accepted.TrackID, failed)
		}
		if processed >= track.TotalCount {
			slog.Info("knowledge document processed", "track_id", accepted.TrackID, "source_key", accepted.SourceKey, "title", draft.Title)
			return false, nil
		}
	}
	slog.Warn("knowledge document still processing after wait timeout; continuing", "track_id", accepted.TrackID, "title", draft.Title)
	return false, nil
}
