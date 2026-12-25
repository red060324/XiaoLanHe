package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledgelightrag "github.com/red060324/XiaoLanHe/internal/knowledge/repository/lightrag"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
)

//go:embed alias_overrides.json
var embeddedOverridesJSON []byte

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, buildLightRAGStore)
	os.Exit(code)
}

func run(
	ctx context.Context,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
	storeFactory func(readTimeout, mergeTimeout time.Duration) (knowledgeuc.GraphAliasStore, error),
) int {
	fs := flag.NewFlagSet("normalize-knowledge-graph", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		healthFlag   = fs.Bool("health", false, "run read-only structural health audit and output JSON report (mutually exclusive with --apply)")
		fullTypeScan = fs.Bool("full-type-scan", false, "probe every entity type serially during --health to avoid 1000-node snapshot truncation (requires --health)")
		applyFlag    = fs.Bool("apply", false, "execute planned merges via official LightRAG /graph/entities/merge (default is read-only preview)")
		expectPlan   = fs.String("expect-plan", "", "required SHA-256 planDigest from preview before --apply")
		overridesArg = fs.String("overrides", "", "optional override source: empty (none, default), 'embedded', file path, or '-' for stdin")
		readTimeout  = fs.Duration("read-timeout", 30*time.Second, "per-request timeout for read endpoints")
		mergeTimeout = fs.Duration("merge-timeout", 120*time.Second, "per-request timeout for POST /graph/entities/merge")
		readDelay    = fs.Duration("read-delay", 20*time.Millisecond, "polite delay between serial GET /graphs candidate requests")
		mergeDelay   = fs.Duration("merge-delay", 200*time.Millisecond, "polite delay between serial merge requests")
	)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *healthFlag && *applyFlag {
		fmt.Fprintln(stderr, "error: --health and --apply are mutually exclusive")
		return 2
	}
	if *fullTypeScan && !*healthFlag {
		fmt.Fprintln(stderr, "error: --full-type-scan requires --health")
		return 2
	}
	if *applyFlag && strings.TrimSpace(*expectPlan) == "" {
		fmt.Fprintln(stderr, "error: --apply requires --expect-plan=<sha256> from a prior preview")
		return 2
	}

	overrides, err := loadOverrides(*overridesArg, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "error: load overrides: %v\n", err)
		return 2
	}

	store, err := storeFactory(*readTimeout, *mergeTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "error: init LightRAG client: %v\n", err)
		return 1
	}
	svc := knowledgeuc.NewGraphAliasService(store, knowledgeuc.GraphAliasOptions{
		ReadDelay:  *readDelay,
		MergeDelay: *mergeDelay,
	})

	if *healthFlag {
		report, err := svc.Health(ctx, overrides, *fullTypeScan)
		if err != nil {
			fmt.Fprintf(stderr, "error: health check failed: %v\n", err)
			return 1
		}
		return writeJSON(stdout, stderr, report)
	}

	if !*applyFlag {
		plan, err := svc.Plan(ctx, overrides)
		if err != nil {
			fmt.Fprintf(stderr, "error: preview plan failed: %v\n", err)
			return 1
		}
		return writeJSON(stdout, stderr, plan)
	}

	res, err := svc.Apply(ctx, overrides, *expectPlan)
	_ = writeJSON(stdout, stderr, res)
	if err != nil {
		fmt.Fprintf(stderr, "error: apply failed: %v\n", err)
		return 1
	}
	return 0
}

func loadOverrides(spec string, stdin io.Reader) (*knowledgeentity.GraphAliasOverrideFile, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	var raw []byte
	var err error
	switch spec {
	case "embedded":
		raw = embeddedOverridesJSON
	case "-":
		raw, err = io.ReadAll(io.LimitReader(stdin, 2<<20))
	default:
		raw, err = os.ReadFile(spec)
	}
	if err != nil {
		return nil, err
	}
	return knowledgeentity.ParseGraphAliasOverrides(raw)
}

func writeJSON(stdout, stderr io.Writer, v any) int {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "error: marshal output: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, string(raw))
	return 0
}

func buildLightRAGStore(readTimeout, mergeTimeout time.Duration) (knowledgeuc.GraphAliasStore, error) {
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
		if n, err := strconv.Atoi(rawW); err == nil && n > 0 {
			expectedWorkers = n
		}
	}
	return knowledgelightrag.NewClient(knowledgelightrag.Config{
		BaseURL:          baseURL,
		APIKey:           apiKey,
		Workspace:        workspace,
		WorkingDirectory: workingDir,
		KVStorage:        envOrDefault("XLH_LIGHTRAG_KV_STORAGE", "PGKVStorage"),
		VectorStorage:    envOrDefault("XLH_LIGHTRAG_VECTOR_STORAGE", "PGVectorStorage"),
		GraphStorage:     envOrDefault("XLH_LIGHTRAG_GRAPH_STORAGE", "PGGraphStorage"),
		DocStatusStorage: envOrDefault("XLH_LIGHTRAG_DOC_STATUS_STORAGE", "PGDocStatusStorage"),
		ExpectedWorkers:  expectedWorkers,
		FenceMode:        envOrDefault("XLH_LIGHTRAG_FENCE_MODE", "none"),
		AllowInsecure:    true,
		Timeout:          readTimeout,
		MergeTimeout:     mergeTimeout,
	})
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
