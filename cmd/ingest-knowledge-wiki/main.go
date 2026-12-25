package main

import (
	"context"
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

	"github.com/red060324/XiaoLanHe/internal/config"
	knowledgefactory "github.com/red060324/XiaoLanHe/internal/knowledge/providerfactory"
	knowledgelightrag "github.com/red060324/XiaoLanHe/internal/knowledge/repository/lightrag"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	"github.com/red060324/XiaoLanHe/internal/knowledge/wiki"
	"github.com/red060324/XiaoLanHe/internal/storage"
)

func main() {
	var (
		exportPath  = flag.String("export", "", "export cleaned 8-game MediaWiki corpus to JSON file path (or '-' for stdout)")
		importPath  = flag.String("import", "", "import JSON corpus bundle from file path (or '-' for stdin) via official LightRAG HTTP API")
		gamesCSV    = flag.String("games", "", "optional comma-separated gameCodes to filter default wiki specs during --export")
		translateZH = flag.Bool("translate-zh", false, "translate & normalize exported English wiki prose into Simplified Chinese using OpenAI-compatible chat model")
		pruneLegacy = flag.Bool("prune-legacy", false, "before importing, delete legacy opaque-hash Steam boilerplate/announcement documents (never deletes xlh-g-* or admin game-less guides)")
		dryRun      = flag.Bool("dry-run", false, "preview --prune-legacy / --import actions without mutating LightRAG")
		docTimeout  = flag.Duration("doc-timeout", 180*time.Second, "per-document LightRAG track indexing timeout")
		docDelay    = flag.Duration("delay", 1*time.Second, "polite delay between serial LightRAG documents")
		exportDelay = flag.Duration("export-delay", 400*time.Millisecond, "polite delay between MediaWiki API calls during --export")
	)
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	if *exportPath == "" && *importPath == "" && !*pruneLegacy {
		slog.Error("at least one of --export, --import, or --prune-legacy is required")
		os.Exit(2)
	}
	if *exportPath != "" && (*importPath != "" || *pruneLegacy) {
		slog.Error("--export cannot be combined with --import or --prune-legacy")
		os.Exit(2)
	}

	ctx := context.Background()
	if *exportPath != "" {
		specs := filterSpecsByGames(wiki.DefaultPageSpecs(), *gamesCSV)
		if len(specs) == 0 {
			slog.Error("no wiki specs matched --games filter", "games", *gamesCSV)
			os.Exit(2)
		}
		var translator wiki.Translator
		if *translateZH {
			baseURL := strings.TrimSpace(os.Getenv("XLH_AI_BASE_URL"))
			apiKey := strings.TrimSpace(os.Getenv("XLH_AI_API_KEY"))
			model := strings.TrimSpace(os.Getenv("XLH_AI_CHAT_MODEL"))
			if baseURL == "" || apiKey == "" || model == "" {
				slog.Error("--translate-zh requires XLH_AI_BASE_URL, XLH_AI_API_KEY, and XLH_AI_CHAT_MODEL")
				os.Exit(2)
			}
			translator = &wiki.OpenAICompatibleTranslator{BaseURL: baseURL, APIKey: apiKey, Model: model}
		}
		res, err := wiki.ExportCorpus(ctx, specs, wiki.ExportOptions{
			Translator:   translator,
			RequestDelay: *exportDelay,
		})
		if err != nil {
			slog.Error("export wiki corpus failed", "error", err)
			os.Exit(1)
		}
		raw, err := json.MarshalIndent(res.Bundle, "", "  ")
		if err != nil {
			slog.Error("marshal corpus bundle failed", "error", err)
			os.Exit(1)
		}
		if *exportPath == "-" {
			fmt.Println(string(raw))
		} else if err := os.WriteFile(*exportPath, raw, 0o644); err != nil {
			slog.Error("write corpus bundle failed", "path", *exportPath, "error", err)
			os.Exit(1)
		}
		slog.Info("wiki corpus exported", "documents", len(res.Bundle.Documents), "skipped", len(res.Skipped), "translated", res.Bundle.Translated)
		return
	}

	client, cleanup, err := buildKnowledgeProvider(ctx)
	if err != nil {
		slog.Error("configure knowledge provider failed", "error", err)
		os.Exit(1)
	}
	defer cleanup()
	if _, err := client.Health(ctx); err != nil {
		slog.Error("knowledge provider health check failed", "error", err)
		os.Exit(1)
	}

	if *importPath == "" && *pruneLegacy {
		pr, err := wiki.PruneLegacyNoise(ctx, client, *dryRun, 1500*time.Millisecond)
		if err != nil {
			slog.Error("prune legacy noise failed", "error", err)
			os.Exit(1)
		}
		out, _ := json.MarshalIndent(pr, "", "  ")
		fmt.Println(string(out))
		return
	}

	bundle, err := readBundle(*importPath, os.Stdin)
	if err != nil {
		slog.Error("read corpus bundle failed", "error", err)
		os.Exit(1)
	}
	report, err := wiki.ImportBundle(ctx, client, bundle, wiki.ImportOptions{
		PruneLegacy: *pruneLegacy,
		DryRun:      *dryRun,
		DocTimeout:  *docTimeout,
		DocDelay:    *docDelay,
	})
	out, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(out))
	if err != nil {
		slog.Error("import corpus bundle completed with errors", "error", err)
		os.Exit(1)
	}
}

func filterSpecsByGames(specs []wiki.PageSpec, csv string) []wiki.PageSpec {
	csv = strings.TrimSpace(csv)
	if csv == "" {
		return specs
	}
	want := make(map[string]bool)
	for _, part := range strings.Split(csv, ",") {
		if g := strings.ToLower(strings.TrimSpace(part)); g != "" {
			want[g] = true
		}
	}
	var out []wiki.PageSpec
	for _, s := range specs {
		if want[strings.ToLower(s.GameCode)] {
			out = append(out, s)
		}
	}
	return out
}

func readBundle(path string, stdin io.Reader) (wiki.Bundle, error) {
	var (
		raw []byte
		err error
	)
	if path == "-" {
		raw, err = io.ReadAll(io.LimitReader(stdin, 16<<20))
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return wiki.Bundle{}, err
	}
	var b wiki.Bundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return wiki.Bundle{}, fmt.Errorf("decode bundle JSON: %w", err)
	}
	if len(b.Documents) == 0 {
		return wiki.Bundle{}, errors.New("bundle contains no documents")
	}
	return b, nil
}

func buildKnowledgeProvider(ctx context.Context) (knowledgeuc.Provider, func(), error) {
	providerName := strings.ToLower(strings.TrimSpace(envOr("XLH_KNOWLEDGE_PROVIDER", "lightrag")))
	if providerName == "lightrag" {
		client, err := buildLightRAGClient()
		return client, func() {}, err
	}
	if providerName != "graphiti" {
		return nil, func() {}, fmt.Errorf("unsupported XLH_KNOWLEDGE_PROVIDER %q", providerName)
	}
	dbURL := strings.TrimSpace(os.Getenv("XLH_DATABASE_URL"))
	if dbURL == "" {
		return nil, func() {}, errors.New("XLH_DATABASE_URL is required when XLH_KNOWLEDGE_PROVIDER=graphiti")
	}
	dbCfg, err := config.LoadDatabaseConfig()
	if err != nil {
		return nil, func() {}, fmt.Errorf("load database config: %w", err)
	}
	stores, err := storage.Open(ctx, dbURL, dbCfg)
	if err != nil {
		return nil, func() {}, fmt.Errorf("open PostgreSQL storage: %w", err)
	}
	if err := stores.Migrate(ctx); err != nil {
		stores.Close()
		return nil, func() {}, fmt.Errorf("migrate PostgreSQL storage: %w", err)
	}
	ingestTimeout := 180 * time.Second
	if raw := strings.TrimSpace(os.Getenv("XLH_GRAPHITI_INGEST_TIMEOUT")); raw != "" {
		if d, dErr := time.ParseDuration(raw); dErr == nil && d > 0 {
			ingestTimeout = d
		}
	}
	built, err := knowledgefactory.Build(config.AdvancedAIConfig{
		KnowledgeProvider: "graphiti",
		Graphiti: config.GraphitiConfig{
			BaseURL:       envOr("XLH_GRAPHITI_BASE_URL", "http://graphiti:9622"),
			APIKey:        strings.TrimSpace(os.Getenv("XLH_GRAPHITI_API_KEY")),
			AllowInsecure: true,
			Timeout:       30 * time.Second,
			QueryTimeout:  15 * time.Second,
			IngestTimeout: ingestTimeout,
		},
	}, stores.KnowledgeTruth)
	if err != nil {
		stores.Close()
		return nil, func() {}, err
	}
	if _, err := built.RecoverStale(ctx); err != nil {
		slog.Warn("recover stale knowledge docs failed", "error", err)
	}
	cleanup := func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = built.Shutdown(shutdownCtx)
		stores.Close()
	}
	return built.Provider, cleanup, nil
}

func buildLightRAGClient() (*knowledgelightrag.Client, error) {
	baseURL := strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_BASE_URL"))
	if baseURL == "" {
		baseURL = "http://lightrag:9621"
	}
	apiKey := strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_API_KEY"))
	workspace := strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_WORKSPACE"))
	if workspace == "" {
		workspace = "xiaolanhe_v1"
	}
	workingDir := strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_WORKING_DIR"))
	if workingDir == "" {
		workingDir = "/app/data/rag_storage"
	}
	expectedWorkers := 1
	if rawW := strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_EXPECTED_WORKERS")); rawW != "" {
		if parsed, err := strconv.Atoi(rawW); err == nil && parsed >= 0 {
			expectedWorkers = parsed
		}
	}
	return knowledgelightrag.NewClient(knowledgelightrag.Config{
		BaseURL:          baseURL,
		APIKey:           apiKey,
		Workspace:        workspace,
		WorkingDirectory: workingDir,
		KVStorage:        envOr("XLH_LIGHTRAG_KV_STORAGE", "PGKVStorage"),
		VectorStorage:    envOr("XLH_LIGHTRAG_VECTOR_STORAGE", "PGVectorStorage"),
		GraphStorage:     envOr("XLH_LIGHTRAG_GRAPH_STORAGE", "PGGraphStorage"),
		DocStatusStorage: envOr("XLH_LIGHTRAG_DOC_STATUS_STORAGE", "PGDocStatusStorage"),
		ExpectedWorkers:  expectedWorkers,
		FenceMode:        envOr("XLH_LIGHTRAG_FENCE_MODE", "none"),
		AllowInsecure:    true,
		Timeout:          30 * time.Second,
	})
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
