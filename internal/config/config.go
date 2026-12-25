package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env                     string
	Address                 string
	DatabaseURL             string
	AIBaseURL               string
	AIAPIKey                string
	AIModel                 string
	AIFastModel             string
	AITemperature           float32
	AIStructuredTemperature float32
	AITimeout               time.Duration
	DirectPrompt            string
	SynthesisPrompt         string
	ResearchTimeout         time.Duration
	ResearchToolTimeout     time.Duration
	ResearchMaxIterations   int
	ResearchMaxToolCalls    int
	SearchEnabled           bool
	SearchProvider          string
	SearchEndpoint          string
	SearchTimeout           time.Duration
	SearchMaxResults        int
	TavilySearch            TavilySearchConfig
	WebFetch                WebFetchConfig
	DeepSearch              DeepSearchConfig
	SteamPrice              SteamPriceConfig
	Observability           ObservabilityConfig
	CookieSecure            bool
	PublicOrigin            string
	MetricsToken            string
	Redis                   RedisConfig
	FlashSale               FlashSaleConfig
	AdvancedAI              AdvancedAIConfig
	Database                DatabaseConfig
}

type SteamPriceConfig struct {
	Regions   []string
	Timeout   time.Duration
	PriceTTL  time.Duration
	SearchTTL time.Duration
}

type TavilySearchConfig struct {
	BaseURL       string
	APIKey        string
	SearchDepth   string
	AllowInsecure bool
}

type WebFetchConfig struct {
	Enabled            bool
	CrawlerImpls       []string
	NaiveTimeout       time.Duration
	TavilyTimeout      time.Duration
	CacheTTL           time.Duration
	MinValidChars      int
	RawMaxChars        int
	PassthroughChars   int
	ExtractTargetChars int
}

type DeepSearchConfig struct {
	Timeout         time.Duration
	WebTimeout      time.Duration
	MaxResults      int
	MaxRounds       int
	PerRoundFetch   int
	MaxFetchedPages int
	MaxModelCalls   int
	MaxToolCalls    int
}

type ObservabilityConfig struct {
	Enabled      bool
	OTLPEndpoint string
	ServiceName  string
	SampleRatio  float64
}

type RedisConfig struct {
	URL           string
	AllowInsecure bool
	KeyPrefix     string
}

type DatabaseConfig struct {
	MaxOpenConnections    int
	MaxIdleConnections    int
	ConnectionMaxLifetime time.Duration
	ConnectionMaxIdleTime time.Duration
	MigrationLockTimeout  time.Duration
	AllowInsecure         bool
	TLSCAFile             string
	TLSServerName         string
	TLSCertificateFile    string
	TLSKeyFile            string
}

type AdvancedAIConfig struct {
	Enabled                                     bool
	KnowledgeProvider                           string
	LightRAG                                    LightRAGConfig
	Graphiti                                    GraphitiConfig
	OverallTimeout                              time.Duration
	MaxModelCalls, MaxToolCalls, MaxDelegations int
	CopilotMaxIterations                        int
	PlanningTimeout                             time.Duration
	PlanningMaxIterations, PlanningMaxToolCalls int
	SummaryTimeout                              time.Duration
	SummaryThreshold, SummaryCap, RecentWindow  int
	SummaryPromptVersion                        string
}

type GraphitiConfig struct {
	BaseURL       string
	APIKey        string
	AllowInsecure bool
	Timeout       time.Duration
	QueryTimeout  time.Duration
	IngestTimeout time.Duration
}

func (c AdvancedAIConfig) ActiveKnowledgeProvider() string {
	p := strings.ToLower(strings.TrimSpace(c.KnowledgeProvider))
	if p == "" {
		return "lightrag"
	}
	return p
}

func (c AdvancedAIConfig) ActiveKnowledgeQueryTimeout() time.Duration {
	if c.ActiveKnowledgeProvider() == "graphiti" && c.Graphiti.QueryTimeout > 0 {
		return c.Graphiti.QueryTimeout
	}
	return c.LightRAG.QueryTimeout
}

func (c AdvancedAIConfig) ActiveKnowledgeTimeout() time.Duration {
	if c.ActiveKnowledgeProvider() == "graphiti" && c.Graphiti.Timeout > 0 {
		return c.Graphiti.Timeout
	}
	return c.LightRAG.Timeout
}

type LightRAGConfig struct {
	BaseURL, APIKey, Workspace, WorkingDirectory    string
	CoreVersion, APIVersion                         string
	KVStorage, VectorStorage, GraphStorage          string
	DocStatusStorage                                string
	ExpectedWorkers                                 int
	FenceMode                                       string
	FencePath, FenceGeneration, FenceContractSHA256 string
	AllowInsecure                                   bool
	Timeout                                         time.Duration
	QueryTimeout                                    time.Duration
}

type FlashSaleConfig struct {
	Enabled                bool
	RedisURL               string
	RedisAllowInsecure     bool
	RedisKeyPrefix         string
	RedisRecoveryGrace     time.Duration
	RocketMQNameServers    []string
	RocketMQAccessKey      string
	RocketMQSecretKey      string
	RocketMQAllowInsecure  bool
	RocketMQTopic          string
	RocketMQProducer       string
	RocketMQConsumer       string
	RocketMQSendTimeout    time.Duration
	RocketMQConsumeTimeout time.Duration
	ConsumerConcurrency    int
	RetryLimit             int
	RecoveryInterval       time.Duration
	RecoveryStale          time.Duration
	RecoveryLease          time.Duration
	RecoveryBatch          int
	ExpiryInterval         time.Duration
	ExpiryBatch            int
	ReleaseInterval        time.Duration
	ReleaseBatch           int
	ReleaseLease           time.Duration
}

var rocketMQNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,126}$`)

func loadRuntimeEnv() (string, error) {
	mode := strings.ToLower(strings.TrimSpace(env("XLH_ENV", "prod")))
	switch mode {
	case "local", "docker", "prod":
		return mode, nil
	default:
		return "", errors.New("XLH_ENV must be local, docker, or prod")
	}
}

func defaultAllowInsecure() string {
	mode := strings.ToLower(strings.TrimSpace(env("XLH_ENV", "prod")))
	if mode == "local" || mode == "docker" {
		return "true"
	}
	return "false"
}

func Load() (Config, error) {
	runtimeEnv, err := loadRuntimeEnv()
	if err != nil {
		return Config{}, err
	}
	redisCfg, err := loadRedis()
	if err != nil {
		return Config{}, err
	}
	flashSale, err := loadFlashSale(redisCfg)
	if err != nil {
		return Config{}, err
	}
	timeout, err := time.ParseDuration(env("XLH_AI_TIMEOUT", "45s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse XLH_AI_TIMEOUT: %w", err)
	}
	if timeout <= 0 {
		return Config{}, errors.New("XLH_AI_TIMEOUT must be positive")
	}
	answerTemp, err := parseFloat32Range("XLH_AI_TEMPERATURE", 0.35, 0.0, 2.0)
	if err != nil {
		return Config{}, err
	}
	structuredTemp, err := parseFloat32Range("XLH_AI_STRUCTURED_TEMPERATURE", 0.0, 0.0, 1.0)
	if err != nil {
		return Config{}, err
	}
	searchTimeout, err := time.ParseDuration(env("XLH_SEARCH_TIMEOUT", "5s"))
	if err != nil || searchTimeout <= 0 {
		return Config{}, errors.New("XLH_SEARCH_TIMEOUT must be a positive duration")
	}
	searchMaxResults, err := positiveInt("XLH_SEARCH_MAX_RESULTS", 8)
	if err != nil || searchMaxResults > 20 {
		return Config{}, errors.New("XLH_SEARCH_MAX_RESULTS must be between 1 and 20")
	}
	searchEnabled, err := strconv.ParseBool(env("XLH_SEARCH_ENABLED", "true"))
	if err != nil {
		return Config{}, errors.New("XLH_SEARCH_ENABLED must be true or false")
	}
	searchProvider := strings.ToLower(strings.TrimSpace(env("XLH_SEARCH_PROVIDER", "auto")))
	if searchProvider != "auto" && searchProvider != "tavily" && searchProvider != "searxng" {
		return Config{}, errors.New("XLH_SEARCH_PROVIDER must be auto, tavily, or searxng")
	}
	tavilyCfg, err := loadTavilySearch(searchEnabled, searchProvider)
	if err != nil {
		return Config{}, err
	}
	webFetchCfg, err := loadWebFetch()
	if err != nil {
		return Config{}, err
	}
	deepSearchCfg, err := loadDeepSearch()
	if err != nil {
		return Config{}, err
	}
	steamPriceCfg, err := loadSteamPrice()
	if err != nil {
		return Config{}, err
	}
	observabilityCfg, err := loadObservability()
	if err != nil {
		return Config{}, err
	}
	researchTimeout, err := positiveDuration("XLH_RESEARCH_TIMEOUT", "25s")
	if err != nil {
		return Config{}, err
	}
	researchToolTimeout, err := positiveDuration("XLH_RESEARCH_TOOL_TIMEOUT", "10s")
	if err != nil {
		return Config{}, err
	}
	researchMaxIterations, err := positiveInt("XLH_RESEARCH_MAX_ITERATIONS", 6)
	if err != nil {
		return Config{}, err
	}
	researchMaxToolCalls, err := positiveInt("XLH_RESEARCH_MAX_TOOL_CALLS", 8)
	if err != nil {
		return Config{}, err
	}
	promptPath := env("XLH_DIRECT_PROMPT_FILE", "prompts/main-agent-direct.md")
	prompt, err := os.ReadFile(promptPath)
	if err != nil {
		return Config{}, err
	}
	synthesisPrompt, err := os.ReadFile(env("XLH_SYNTHESIS_PROMPT_FILE", "prompts/synthesis.md"))
	if err != nil {
		return Config{}, err
	}

	aiModel := env("XLH_AI_CHAT_MODEL", "qwen3.5-flash")
	cfg := Config{
		Env:                     runtimeEnv,
		Address:                 listenAddress(),
		DatabaseURL:             os.Getenv("XLH_DATABASE_URL"),
		AIBaseURL:               normalizeAIBaseURL(env("XLH_AI_BASE_URL", "https://dashscope.aliyuncs.com/compatible-mode/v1")),
		AIAPIKey:                first(os.Getenv("XLH_AI_API_KEY"), os.Getenv("DASHSCOPE_API_KEY")),
		AIModel:                 aiModel,
		AIFastModel:             strings.TrimSpace(env("XLH_AI_FAST_MODEL", aiModel)),
		AITemperature:           answerTemp,
		AIStructuredTemperature: structuredTemp,
		AITimeout:               timeout,
		DirectPrompt:            string(prompt),
		SynthesisPrompt:         string(synthesisPrompt),
		ResearchTimeout:         researchTimeout,
		ResearchToolTimeout:     researchToolTimeout,
		ResearchMaxIterations:   researchMaxIterations,
		ResearchMaxToolCalls:    researchMaxToolCalls,
		SearchEnabled:           searchEnabled,
		SearchProvider:          searchProvider,
		SearchEndpoint:          strings.TrimSpace(env("SEARXNG_BASE_URL", "http://127.0.0.1:8080")),
		SearchTimeout:           searchTimeout,
		SearchMaxResults:        searchMaxResults,
		TavilySearch:            tavilyCfg,
		WebFetch:                webFetchCfg,
		DeepSearch:              deepSearchCfg,
		SteamPrice:              steamPriceCfg,
		Observability:           observabilityCfg,
		CookieSecure:            !strings.EqualFold(env("XLH_COOKIE_SECURE", "true"), "false"),
		PublicOrigin:            strings.TrimRight(os.Getenv("XLH_PUBLIC_ORIGIN"), "/"),
		MetricsToken:            strings.TrimSpace(os.Getenv("XLH_METRICS_TOKEN")),
		Redis:                   redisCfg,
		FlashSale:               flashSale,
	}
	if cfg.Database, err = loadDatabase(); err != nil {
		return Config{}, err
	}
	cfg.AdvancedAI, err = loadAdvancedAI()
	if err != nil {
		return Config{}, err
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("XLH_DATABASE_URL is required")
	}
	if cfg.AIAPIKey == "" {
		return Config{}, errors.New("XLH_AI_API_KEY or DASHSCOPE_API_KEY is required")
	}
	if cfg.MetricsToken != "" && !validSecret(cfg.MetricsToken) {
		return Config{}, errors.New("XLH_METRICS_TOKEN must contain 32 to 512 characters without line breaks")
	}
	if cfg.FlashSale.Enabled && cfg.MetricsToken == "" {
		return Config{}, errors.New("XLH_METRICS_TOKEN is required when flash sale is enabled")
	}
	return cfg, nil
}

func loadTavilySearch(searchEnabled bool, provider string) (TavilySearchConfig, error) {
	allowInsecure, err := strconv.ParseBool(env("XLH_TAVILY_ALLOW_INSECURE", "false"))
	if err != nil {
		return TavilySearchConfig{}, errors.New("XLH_TAVILY_ALLOW_INSECURE must be true or false")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(env("XLH_TAVILY_BASE_URL", "https://api.tavily.com")), "/")
	parsed, parseErr := url.Parse(baseURL)
	if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return TavilySearchConfig{}, errors.New("XLH_TAVILY_BASE_URL must be an absolute http(s) URL without credentials")
	}
	if parsed.Scheme == "http" && !allowInsecure {
		return TavilySearchConfig{}, errors.New("XLH_TAVILY_BASE_URL must use https unless XLH_TAVILY_ALLOW_INSECURE=true")
	}
	apiKey := strings.TrimSpace(os.Getenv("XLH_TAVILY_API_KEY"))
	if strings.ContainsAny(apiKey, "\r\n") {
		return TavilySearchConfig{}, errors.New("XLH_TAVILY_API_KEY must not contain line breaks")
	}
	if searchEnabled && provider == "tavily" && apiKey == "" {
		return TavilySearchConfig{}, errors.New("XLH_TAVILY_API_KEY is required when XLH_SEARCH_PROVIDER=tavily")
	}
	depth := strings.ToLower(strings.TrimSpace(env("XLH_TAVILY_SEARCH_DEPTH", "basic")))
	if depth != "basic" && depth != "advanced" && depth != "fast" && depth != "ultra-fast" {
		return TavilySearchConfig{}, errors.New("XLH_TAVILY_SEARCH_DEPTH must be basic, advanced, fast, or ultra-fast")
	}
	return TavilySearchConfig{
		BaseURL:       baseURL,
		APIKey:        apiKey,
		SearchDepth:   depth,
		AllowInsecure: allowInsecure,
	}, nil
}

func loadWebFetch() (WebFetchConfig, error) {
	enabled, err := strconv.ParseBool(env("XLH_WEB_FETCH_ENABLED", "true"))
	if err != nil {
		return WebFetchConfig{}, errors.New("XLH_WEB_FETCH_ENABLED must be true or false")
	}
	rawImpls := splitNonEmpty(env("XLH_CRAWLER_IMPLS", "naive,tavily"))
	if len(rawImpls) == 0 {
		return WebFetchConfig{}, errors.New("XLH_CRAWLER_IMPLS must specify at least one crawler implementation")
	}
	impls := make([]string, 0, len(rawImpls))
	seen := map[string]bool{}
	for _, item := range rawImpls {
		name := strings.ToLower(item)
		if name != "naive" && name != "tavily" {
			return WebFetchConfig{}, fmt.Errorf("unsupported crawler implementation %q in XLH_CRAWLER_IMPLS", item)
		}
		if !seen[name] {
			seen[name] = true
			impls = append(impls, name)
		}
	}
	naiveTimeout, err := positiveDuration("XLH_WEB_FETCH_NAIVE_TIMEOUT", "2500ms")
	if err != nil {
		return WebFetchConfig{}, err
	}
	tavilyTimeout, err := positiveDuration("XLH_WEB_FETCH_TAVILY_TIMEOUT", "12s")
	if err != nil {
		return WebFetchConfig{}, err
	}
	cacheTTL, err := time.ParseDuration(env("XLH_WEB_FETCH_CACHE_TTL", "15m"))
	if err != nil || cacheTTL < 0 {
		return WebFetchConfig{}, errors.New("XLH_WEB_FETCH_CACHE_TTL must be a non-negative duration")
	}
	minValid, err := positiveInt("XLH_WEB_FETCH_MIN_VALID_CHARS", 250)
	if err != nil || minValid < 50 || minValid > 5_000 {
		return WebFetchConfig{}, errors.New("XLH_WEB_FETCH_MIN_VALID_CHARS must be between 50 and 5000")
	}
	rawMax, err := positiveInt("XLH_WEB_FETCH_RAW_MAX_CHARS", 50_000)
	if err != nil || rawMax < 2_000 || rawMax > 200_000 {
		return WebFetchConfig{}, errors.New("XLH_WEB_FETCH_RAW_MAX_CHARS must be between 2000 and 200000")
	}
	passthrough, err := positiveInt("XLH_WEB_FETCH_PASSTHROUGH_CHARS", 7_000)
	if err != nil || passthrough < 1_000 || passthrough > rawMax {
		return WebFetchConfig{}, errors.New("XLH_WEB_FETCH_PASSTHROUGH_CHARS must be between 1000 and XLH_WEB_FETCH_RAW_MAX_CHARS")
	}
	extractTarget, err := positiveInt("XLH_WEB_FETCH_EXTRACT_TARGET_CHARS", 2_500)
	if err != nil || extractTarget < 500 || extractTarget > passthrough {
		return WebFetchConfig{}, errors.New("XLH_WEB_FETCH_EXTRACT_TARGET_CHARS must be between 500 and XLH_WEB_FETCH_PASSTHROUGH_CHARS")
	}
	return WebFetchConfig{
		Enabled:            enabled,
		CrawlerImpls:       impls,
		NaiveTimeout:       naiveTimeout,
		TavilyTimeout:      tavilyTimeout,
		CacheTTL:           cacheTTL,
		MinValidChars:      minValid,
		RawMaxChars:        rawMax,
		PassthroughChars:   passthrough,
		ExtractTargetChars: extractTarget,
	}, nil
}

func loadDeepSearch() (DeepSearchConfig, error) {
	timeout, err := positiveDuration("XLH_DEEP_SEARCH_TIMEOUT", "75s")
	if err != nil || timeout > 3*time.Minute {
		return DeepSearchConfig{}, errors.New("XLH_DEEP_SEARCH_TIMEOUT must be a positive duration up to 3m")
	}
	webTimeout, err := positiveDuration("XLH_DEEP_SEARCH_WEB_TIMEOUT", "8s")
	if err != nil || webTimeout > timeout {
		return DeepSearchConfig{}, errors.New("XLH_DEEP_SEARCH_WEB_TIMEOUT must be positive and not exceed XLH_DEEP_SEARCH_TIMEOUT")
	}
	maxResults, err := positiveInt("XLH_DEEP_SEARCH_MAX_RESULTS", 8)
	if err != nil || maxResults > 20 {
		return DeepSearchConfig{}, errors.New("XLH_DEEP_SEARCH_MAX_RESULTS must be between 1 and 20")
	}
	maxRounds, err := positiveInt("XLH_DEEP_SEARCH_MAX_ROUNDS", 3)
	if err != nil || maxRounds > 4 {
		return DeepSearchConfig{}, errors.New("XLH_DEEP_SEARCH_MAX_ROUNDS must be between 1 and 4")
	}
	perRoundFetch, err := positiveInt("XLH_DEEP_SEARCH_PER_ROUND_FETCH", 3)
	if err != nil || perRoundFetch > 4 {
		return DeepSearchConfig{}, errors.New("XLH_DEEP_SEARCH_PER_ROUND_FETCH must be between 1 and 4")
	}
	maxFetched, err := positiveInt("XLH_DEEP_SEARCH_MAX_FETCHED_PAGES", 6)
	if err != nil || maxFetched > 10 || perRoundFetch > maxFetched {
		return DeepSearchConfig{}, errors.New("XLH_DEEP_SEARCH_MAX_FETCHED_PAGES must be between XLH_DEEP_SEARCH_PER_ROUND_FETCH and 10")
	}
	maxModelCalls, err := positiveInt("XLH_DEEP_SEARCH_MAX_MODEL_CALLS", 12)
	if err != nil || maxModelCalls < 2 || maxModelCalls > 24 {
		return DeepSearchConfig{}, errors.New("XLH_DEEP_SEARCH_MAX_MODEL_CALLS must be between 2 and 24")
	}
	maxToolCalls, err := positiveInt("XLH_DEEP_SEARCH_MAX_TOOL_CALLS", 20)
	if err != nil || maxToolCalls < 2 || maxToolCalls > 32 {
		return DeepSearchConfig{}, errors.New("XLH_DEEP_SEARCH_MAX_TOOL_CALLS must be between 2 and 32")
	}
	return DeepSearchConfig{
		Timeout:         timeout,
		WebTimeout:      webTimeout,
		MaxResults:      maxResults,
		MaxRounds:       maxRounds,
		PerRoundFetch:   perRoundFetch,
		MaxFetchedPages: maxFetched,
		MaxModelCalls:   maxModelCalls,
		MaxToolCalls:    maxToolCalls,
	}, nil
}

func loadSteamPrice() (SteamPriceConfig, error) {
	regions := splitNonEmpty(env("XLH_STEAM_PRICE_REGIONS", "CN,HK,TW,US,JP"))
	timeout, err := positiveDuration("XLH_STEAM_PRICE_TIMEOUT", "4s")
	if err != nil {
		return SteamPriceConfig{}, err
	}
	priceTTL, err := positiveDuration("XLH_STEAM_PRICE_TTL", "30m")
	if err != nil {
		return SteamPriceConfig{}, err
	}
	searchTTL, err := positiveDuration("XLH_STEAM_SEARCH_TTL", "6h")
	if err != nil {
		return SteamPriceConfig{}, err
	}
	return SteamPriceConfig{
		Regions:   regions,
		Timeout:   timeout,
		PriceTTL:  priceTTL,
		SearchTTL: searchTTL,
	}, nil
}

func loadObservability() (ObservabilityConfig, error) {
	enabled, err := strconv.ParseBool(env("XLH_OTEL_ENABLED", "false"))
	if err != nil {
		return ObservabilityConfig{}, errors.New("XLH_OTEL_ENABLED must be true or false")
	}
	endpoint := strings.TrimRight(strings.TrimSpace(env("XLH_OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")), "/")
	parsed, parseErr := url.Parse(endpoint)
	if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return ObservabilityConfig{}, errors.New("XLH_OTEL_EXPORTER_OTLP_ENDPOINT must be an absolute http(s) URL without credentials")
	}
	serviceName := strings.TrimSpace(env("XLH_OTEL_SERVICE_NAME", "xiaolanhe"))
	if serviceName == "" || strings.ContainsAny(serviceName, " \t\r\n") {
		return ObservabilityConfig{}, errors.New("XLH_OTEL_SERVICE_NAME must be a non-empty token without whitespace")
	}
	rawRatio := strings.TrimSpace(env("XLH_OTEL_SAMPLE_RATIO", "1.0"))
	sampleRatio, err := strconv.ParseFloat(rawRatio, 64)
	if err != nil || sampleRatio <= 0 || sampleRatio > 1 {
		return ObservabilityConfig{}, errors.New("XLH_OTEL_SAMPLE_RATIO must be a float in (0, 1]")
	}
	return ObservabilityConfig{
		Enabled:      enabled,
		OTLPEndpoint: endpoint,
		ServiceName:  serviceName,
		SampleRatio:  sampleRatio,
	}, nil
}

func loadDatabase() (DatabaseConfig, error) {
	maxOpen, err := positiveInt("XLH_DATABASE_MAX_OPEN_CONNECTIONS", 25)
	if err != nil {
		return DatabaseConfig{}, err
	}
	maxIdle, err := positiveInt("XLH_DATABASE_MAX_IDLE_CONNECTIONS", 10)
	if err != nil {
		return DatabaseConfig{}, err
	}
	lifetime, err := positiveDuration("XLH_DATABASE_CONNECTION_MAX_LIFETIME", "30m")
	if err != nil {
		return DatabaseConfig{}, err
	}
	idleTime, err := positiveDuration("XLH_DATABASE_CONNECTION_MAX_IDLE_TIME", "5m")
	if err != nil {
		return DatabaseConfig{}, err
	}
	lockTimeout, err := positiveDuration("XLH_DATABASE_MIGRATION_LOCK_TIMEOUT", "30s")
	if err != nil {
		return DatabaseConfig{}, err
	}
	allowInsecure, err := strconv.ParseBool(env("XLH_DATABASE_ALLOW_INSECURE", defaultAllowInsecure()))
	if err != nil {
		return DatabaseConfig{}, errors.New("XLH_DATABASE_ALLOW_INSECURE must be true or false")
	}
	if maxIdle > maxOpen || maxOpen > 256 || lifetime > 24*time.Hour || idleTime > lifetime || lockTimeout > 10*time.Minute {
		return DatabaseConfig{}, errors.New("database pool or migration limit exceeds the supported maximum")
	}
	tlsCAFile := strings.TrimSpace(os.Getenv("XLH_DATABASE_TLS_CA_FILE"))
	tlsServerName := strings.TrimSpace(os.Getenv("XLH_DATABASE_TLS_SERVER_NAME"))
	tlsCertificateFile := strings.TrimSpace(os.Getenv("XLH_DATABASE_TLS_CERT_FILE"))
	tlsKeyFile := strings.TrimSpace(os.Getenv("XLH_DATABASE_TLS_KEY_FILE"))
	for name, value := range map[string]string{
		"XLH_DATABASE_TLS_CA_FILE": tlsCAFile, "XLH_DATABASE_TLS_CERT_FILE": tlsCertificateFile, "XLH_DATABASE_TLS_KEY_FILE": tlsKeyFile,
	} {
		if value != "" && (!filepath.IsAbs(value) || filepath.Clean(value) != value) {
			return DatabaseConfig{}, fmt.Errorf("%s must be an absolute normalized path", name)
		}
	}
	if strings.ContainsAny(tlsServerName, "\r\n") {
		return DatabaseConfig{}, errors.New("XLH_DATABASE_TLS_SERVER_NAME must not contain line breaks")
	}
	if (tlsCertificateFile == "") != (tlsKeyFile == "") {
		return DatabaseConfig{}, errors.New("XLH_DATABASE_TLS_CERT_FILE and XLH_DATABASE_TLS_KEY_FILE must be configured together")
	}
	if !allowInsecure && (tlsCAFile == "" || tlsServerName == "") {
		return DatabaseConfig{}, errors.New("XLH_DATABASE_TLS_CA_FILE and XLH_DATABASE_TLS_SERVER_NAME are required in production mode")
	}
	return DatabaseConfig{
		MaxOpenConnections: maxOpen, MaxIdleConnections: maxIdle, ConnectionMaxLifetime: lifetime,
		ConnectionMaxIdleTime: idleTime, MigrationLockTimeout: lockTimeout, AllowInsecure: allowInsecure,
		TLSCAFile: tlsCAFile, TLSServerName: tlsServerName, TLSCertificateFile: tlsCertificateFile, TLSKeyFile: tlsKeyFile,
	}, nil
}

// LoadDatabaseConfig loads the database-only settings used by operator commands
// that intentionally do not need the application's AI, prompt, or HTTP config.
func LoadDatabaseConfig() (DatabaseConfig, error) { return loadDatabase() }

func loadAdvancedAI() (AdvancedAIConfig, error) {
	provider := strings.ToLower(strings.TrimSpace(env("XLH_KNOWLEDGE_PROVIDER", "lightrag")))
	if provider != "lightrag" && provider != "graphiti" {
		return AdvancedAIConfig{}, errors.New("XLH_KNOWLEDGE_PROVIDER must be lightrag or graphiti")
	}
	allowInsecure, err := strconv.ParseBool(env("XLH_LIGHTRAG_ALLOW_INSECURE", defaultAllowInsecure()))
	if err != nil {
		return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_ALLOW_INSECURE must be true or false")
	}
	graphitiAllowInsecure, err := strconv.ParseBool(env("XLH_GRAPHITI_ALLOW_INSECURE", defaultAllowInsecure()))
	if err != nil {
		return AdvancedAIConfig{}, errors.New("XLH_GRAPHITI_ALLOW_INSECURE must be true or false")
	}
	fenceMode := strings.ToLower(strings.TrimSpace(env("XLH_LIGHTRAG_FENCE_MODE", "none")))
	if fenceMode != "none" && fenceMode != "strict" {
		return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_FENCE_MODE must be none or strict")
	}
	expectedWorkers := 0
	if rawWorkers := strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_EXPECTED_WORKERS")); rawWorkers != "" {
		w, wErr := strconv.Atoi(rawWorkers)
		if wErr != nil || w < 0 || w > 16 {
			return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_EXPECTED_WORKERS must be between 0 and 16")
		}
		expectedWorkers = w
	}
	cfg := AdvancedAIConfig{Enabled: true, KnowledgeProvider: provider}
	cfg.LightRAG = LightRAGConfig{
		BaseURL:             strings.TrimRight(strings.TrimSpace(env("XLH_LIGHTRAG_BASE_URL", "https://127.0.0.1:9621")), "/"),
		APIKey:              strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_API_KEY")),
		Workspace:           strings.TrimSpace(env("XLH_LIGHTRAG_WORKSPACE", "xiaolanhe_v1")),
		WorkingDirectory:    strings.TrimSpace(env("XLH_LIGHTRAG_WORKING_DIR", "/app/data/rag_storage")),
		KVStorage:           strings.TrimSpace(env("XLH_LIGHTRAG_KV_STORAGE", "PGKVStorage")),
		VectorStorage:       strings.TrimSpace(env("XLH_LIGHTRAG_VECTOR_STORAGE", "PGVectorStorage")),
		GraphStorage:        strings.TrimSpace(env("XLH_LIGHTRAG_GRAPH_STORAGE", "PGGraphStorage")),
		DocStatusStorage:    strings.TrimSpace(env("XLH_LIGHTRAG_DOC_STATUS_STORAGE", "PGDocStatusStorage")),
		ExpectedWorkers:     expectedWorkers,
		FenceMode:           fenceMode,
		FencePath:           strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_REBUILD_FENCE_DIR")),
		FenceGeneration:     strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_DEPLOYMENT_GENERATION")),
		FenceContractSHA256: strings.TrimSpace(os.Getenv("XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256")),
		AllowInsecure:       allowInsecure,
		CoreVersion:         strings.TrimSpace(env("XLH_LIGHTRAG_CORE_VERSION", "1.5.7")),
		APIVersion:          strings.TrimSpace(env("XLH_LIGHTRAG_API_VERSION", "0344")),
	}
	cfg.Graphiti = GraphitiConfig{
		BaseURL:       strings.TrimRight(strings.TrimSpace(env("XLH_GRAPHITI_BASE_URL", "http://graphiti:9622")), "/"),
		APIKey:        strings.TrimSpace(os.Getenv("XLH_GRAPHITI_API_KEY")),
		AllowInsecure: graphitiAllowInsecure,
	}
	if cfg.LightRAG.Timeout, err = positiveDuration("XLH_LIGHTRAG_TIMEOUT", "15s"); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.LightRAG.QueryTimeout, err = positiveDuration("XLH_LIGHTRAG_QUERY_TIMEOUT", "6s"); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.Graphiti.Timeout, err = positiveDuration("XLH_GRAPHITI_TIMEOUT", "20s"); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.Graphiti.QueryTimeout, err = positiveDuration("XLH_GRAPHITI_QUERY_TIMEOUT", "6s"); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.Graphiti.IngestTimeout, err = positiveDuration("XLH_GRAPHITI_INGEST_TIMEOUT", "180s"); err != nil {
		return AdvancedAIConfig{}, err
	}
	if provider == "lightrag" {
		parsed, parseErr := url.Parse(cfg.LightRAG.BaseURL)
		if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_BASE_URL must be an absolute http(s) URL without credentials, query or fragment")
		}
		if parsed.Scheme == "http" && !cfg.LightRAG.AllowInsecure {
			return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_BASE_URL must use https unless XLH_LIGHTRAG_ALLOW_INSECURE=true")
		}
		if !validSecret(cfg.LightRAG.APIKey) {
			return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_API_KEY must contain 32 to 512 characters without line breaks")
		}
		if !regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`).MatchString(cfg.LightRAG.Workspace) {
			return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_WORKSPACE is invalid")
		}
		if !strings.HasPrefix(cfg.LightRAG.WorkingDirectory, "/") || strings.Contains(cfg.LightRAG.WorkingDirectory, "..") {
			return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_WORKING_DIR must be an absolute normalized path")
		}
		if cfg.LightRAG.FenceMode == "strict" {
			if !filepath.IsAbs(cfg.LightRAG.FencePath) || filepath.Clean(cfg.LightRAG.FencePath) != cfg.LightRAG.FencePath {
				return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_REBUILD_FENCE_DIR must be an absolute normalized path")
			}
			if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`).MatchString(cfg.LightRAG.FenceGeneration) {
				return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_DEPLOYMENT_GENERATION is invalid")
			}
			if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(cfg.LightRAG.FenceContractSHA256) {
				return AdvancedAIConfig{}, errors.New("XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256 must be sha256 followed by 64 lowercase hexadecimal characters")
			}
		}
	} else {
		parsed, parseErr := url.Parse(cfg.Graphiti.BaseURL)
		if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return AdvancedAIConfig{}, errors.New("XLH_GRAPHITI_BASE_URL must be an absolute http(s) URL without credentials, query or fragment")
		}
		if parsed.Scheme == "http" && !cfg.Graphiti.AllowInsecure {
			return AdvancedAIConfig{}, errors.New("XLH_GRAPHITI_BASE_URL must use https unless XLH_GRAPHITI_ALLOW_INSECURE=true")
		}
		if !validSecret(cfg.Graphiti.APIKey) {
			return AdvancedAIConfig{}, errors.New("XLH_GRAPHITI_API_KEY must contain 32 to 512 characters without line breaks")
		}
	}
	if cfg.OverallTimeout, err = positiveDuration("XLH_ASSISTANT_TOTAL_TIMEOUT", "30s"); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.MaxModelCalls, err = positiveInt("XLH_ASSISTANT_MAX_MODEL_CALLS", 6); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.MaxToolCalls, err = positiveInt("XLH_ASSISTANT_MAX_TOOL_CALLS", 8); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.MaxDelegations, err = positiveInt("XLH_ASSISTANT_MAX_DELEGATIONS", 3); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.CopilotMaxIterations, err = positiveInt("XLH_COPILOT_MAX_ITERATIONS", 4); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.PlanningTimeout, err = positiveDuration("XLH_PLANNING_TIMEOUT", "15s"); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.PlanningMaxIterations, err = positiveInt("XLH_PLANNING_MAX_ITERATIONS", 4); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.PlanningMaxToolCalls, err = positiveInt("XLH_PLANNING_MAX_TOOL_CALLS", 4); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.SummaryTimeout, err = positiveDuration("XLH_SUMMARY_TIMEOUT", "10s"); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.SummaryThreshold, err = positiveInt("XLH_SUMMARY_THRESHOLD", 8_000); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.SummaryCap, err = positiveInt("XLH_SUMMARY_CAP", 2_000); err != nil {
		return AdvancedAIConfig{}, err
	}
	if cfg.RecentWindow, err = positiveInt("XLH_RECENT_MESSAGE_WINDOW", 10); err != nil {
		return AdvancedAIConfig{}, err
	}
	cfg.SummaryPromptVersion = strings.TrimSpace(env("XLH_SUMMARY_PROMPT_VERSION", "summary-v1"))
	if cfg.LightRAG.Timeout > cfg.OverallTimeout || cfg.LightRAG.QueryTimeout > cfg.OverallTimeout || cfg.MaxModelCalls > 24 || cfg.MaxToolCalls > 24 || cfg.MaxDelegations > 4 {
		return AdvancedAIConfig{}, errors.New("advanced AI budget exceeds the supported maximum")
	}
	if cfg.CopilotMaxIterations > 4 || cfg.PlanningTimeout > cfg.OverallTimeout || cfg.PlanningMaxIterations > 4 || cfg.PlanningMaxToolCalls > 4 || cfg.SummaryTimeout > cfg.OverallTimeout || cfg.SummaryThreshold > 100_000 || cfg.SummaryCap > 10_000 || cfg.RecentWindow > 32 || !regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$").MatchString(cfg.SummaryPromptVersion) {
		return AdvancedAIConfig{}, errors.New("advanced AI component limit exceeds the supported maximum")
	}
	return cfg, nil
}

func loadRedis() (RedisConfig, error) {
	allowInsecure, err := strconv.ParseBool(env("XLH_REDIS_ALLOW_INSECURE", defaultAllowInsecure()))
	if err != nil {
		return RedisConfig{}, errors.New("XLH_REDIS_ALLOW_INSECURE must be true or false")
	}
	cfg := RedisConfig{
		URL:           strings.TrimSpace(os.Getenv("XLH_REDIS_URL")),
		AllowInsecure: allowInsecure,
		KeyPrefix:     env("XLH_REDIS_KEY_PREFIX", "xlh"),
	}
	if cfg.URL == "" {
		return RedisConfig{}, errors.New("XLH_REDIS_URL is required")
	}
	redisURL, parseErr := url.Parse(cfg.URL)
	redisPassword, hasRedisPassword := "", false
	if parseErr == nil && redisURL != nil && redisURL.User != nil {
		redisPassword, hasRedisPassword = redisURL.User.Password()
	}
	if parseErr != nil || (redisURL.Scheme != "redis" && redisURL.Scheme != "rediss") || redisURL.Host == "" ||
		redisURL.Fragment != "" || strings.ContainsAny(cfg.URL, "\r\n") || !hasRedisPassword || redisPassword == "" {
		return RedisConfig{}, errors.New("XLH_REDIS_URL must be an authenticated redis or rediss URL without a fragment")
	}
	if redisURL.Scheme == "redis" && !cfg.AllowInsecure {
		return RedisConfig{}, errors.New("XLH_REDIS_URL must use rediss unless XLH_REDIS_ALLOW_INSECURE=true")
	}
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`).MatchString(cfg.KeyPrefix) {
		return RedisConfig{}, errors.New("XLH_REDIS_KEY_PREFIX is invalid")
	}
	return cfg, nil
}

func loadFlashSale(redisCfg RedisConfig) (FlashSaleConfig, error) {
	enabled, err := strconv.ParseBool(env("XLH_FLASH_SALE_ENABLED", "false"))
	if err != nil {
		return FlashSaleConfig{}, errors.New("XLH_FLASH_SALE_ENABLED must be true or false")
	}
	cfg := FlashSaleConfig{Enabled: enabled}
	if !enabled {
		return cfg, nil
	}
	cfg.RedisURL = redisCfg.URL
	cfg.RedisAllowInsecure = redisCfg.AllowInsecure
	cfg.RedisKeyPrefix = redisCfg.KeyPrefix
	if cfg.RocketMQAllowInsecure, err = strconv.ParseBool(env("XLH_ROCKETMQ_ALLOW_INSECURE", "false")); err != nil {
		return FlashSaleConfig{}, errors.New("XLH_ROCKETMQ_ALLOW_INSECURE must be true or false")
	}
	cfg.RocketMQNameServers = splitNonEmpty(os.Getenv("XLH_ROCKETMQ_NAMESERVERS"))
	cfg.RocketMQAccessKey = os.Getenv("XLH_ROCKETMQ_ACCESS_KEY")
	cfg.RocketMQSecretKey = os.Getenv("XLH_ROCKETMQ_SECRET_KEY")
	cfg.RocketMQTopic = env("XLH_ROCKETMQ_TOPIC", "XLH_FLASH_SALE_V1")
	cfg.RocketMQProducer = env("XLH_ROCKETMQ_PRODUCER_GROUP", "xlh-flash-sale-producer-v1")
	cfg.RocketMQConsumer = env("XLH_ROCKETMQ_CONSUMER_GROUP", "xlh-flash-sale-consumer-v1")
	if len(cfg.RocketMQNameServers) == 0 {
		return FlashSaleConfig{}, errors.New("XLH_ROCKETMQ_NAMESERVERS is required when flash sale is enabled")
	}
	for _, address := range cfg.RocketMQNameServers {
		host, port, splitErr := net.SplitHostPort(address)
		portNumber, portErr := strconv.Atoi(port)
		if splitErr != nil || strings.TrimSpace(host) == "" || strings.ContainsAny(host, " \t\r\n") || portErr != nil || portNumber < 1 || portNumber > 65535 {
			return FlashSaleConfig{}, errors.New("XLH_ROCKETMQ_NAMESERVERS must contain host:port addresses")
		}
	}
	if (cfg.RocketMQAccessKey == "") != (cfg.RocketMQSecretKey == "") {
		return FlashSaleConfig{}, errors.New("RocketMQ access and secret keys must be configured together")
	}
	if cfg.RocketMQAccessKey == "" && !cfg.RocketMQAllowInsecure {
		return FlashSaleConfig{}, errors.New("RocketMQ access and secret keys are required unless XLH_ROCKETMQ_ALLOW_INSECURE=true")
	}
	if cfg.RocketMQAccessKey != "" && (!rocketMQNamePattern.MatchString(cfg.RocketMQAccessKey) || strings.TrimSpace(cfg.RocketMQSecretKey) == "" || len(cfg.RocketMQSecretKey) > 512 || strings.ContainsAny(cfg.RocketMQSecretKey, "\r\n")) {
		return FlashSaleConfig{}, errors.New("RocketMQ credentials are invalid")
	}
	if !rocketMQNamePattern.MatchString(cfg.RocketMQTopic) || !rocketMQNamePattern.MatchString(cfg.RocketMQProducer) ||
		!rocketMQNamePattern.MatchString(cfg.RocketMQConsumer) {
		return FlashSaleConfig{}, errors.New("RocketMQ topic and group names are invalid")
	}
	if cfg.RedisRecoveryGrace, err = positiveDuration("XLH_FLASH_SALE_RECOVERY_GRACE", "24h"); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.RocketMQSendTimeout, err = positiveDuration("XLH_ROCKETMQ_SEND_TIMEOUT", "3s"); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.RocketMQConsumeTimeout, err = positiveDuration("XLH_ROCKETMQ_CONSUME_TIMEOUT", "30s"); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.RecoveryInterval, err = positiveDuration("XLH_FLASH_SALE_RECOVERY_INTERVAL", "5s"); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.RecoveryStale, err = positiveDuration("XLH_FLASH_SALE_RECOVERY_STALE", "30s"); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.RecoveryLease, err = positiveDuration("XLH_FLASH_SALE_RECOVERY_LEASE", "30s"); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.ExpiryInterval, err = positiveDuration("XLH_FLASH_SALE_EXPIRY_INTERVAL", "5s"); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.ReleaseInterval, err = positiveDuration("XLH_FLASH_SALE_RELEASE_INTERVAL", "2s"); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.ReleaseLease, err = positiveDuration("XLH_FLASH_SALE_RELEASE_LEASE", "30s"); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.ConsumerConcurrency, err = positiveInt("XLH_ROCKETMQ_CONSUMER_CONCURRENCY", 16); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.RetryLimit, err = positiveInt("XLH_ROCKETMQ_RETRY_LIMIT", 16); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.RecoveryBatch, err = positiveInt("XLH_FLASH_SALE_RECOVERY_BATCH", 100); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.ExpiryBatch, err = positiveInt("XLH_FLASH_SALE_EXPIRY_BATCH", 100); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.ReleaseBatch, err = positiveInt("XLH_FLASH_SALE_RELEASE_BATCH", 100); err != nil {
		return FlashSaleConfig{}, err
	}
	if cfg.ConsumerConcurrency > 128 || cfg.RetryLimit > 64 || cfg.RecoveryBatch > 1000 || cfg.ExpiryBatch > 1000 || cfg.ReleaseBatch > 1000 {
		return FlashSaleConfig{}, errors.New("flash sale worker limit exceeds maximum")
	}
	return cfg, nil
}

func splitNonEmpty(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			result = append(result, part)
		}
	}
	return result
}

func validSecret(value string) bool {
	return len(value) >= 32 && len(value) <= 512 && !strings.ContainsAny(value, "\r\n")
}

func positiveDuration(key, fallback string) (time.Duration, error) {
	value, err := time.ParseDuration(env(key, fallback))
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return value, nil
}

func positiveInt(key string, fallback int) (int, error) {
	value, err := strconv.Atoi(env(key, strconv.Itoa(fallback)))
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return value, nil
}

func parseFloat32Range(key string, fallback, minVal, maxVal float64) (float32, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return float32(fallback), nil
	}
	v, err := strconv.ParseFloat(raw, 32)
	if err != nil || v < minVal || v > maxVal {
		return 0, fmt.Errorf("%s must be between %.2f and %.2f", key, minVal, maxVal)
	}
	return float32(v), nil
}

func listenAddress() string {
	if address := os.Getenv("XLH_ADDRESS"); address != "" {
		return address
	}
	return ":" + env("PORT", "8088")
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func first(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func normalizeAIBaseURL(value string) string {
	value = strings.TrimRight(value, "/")
	if strings.HasSuffix(value, "/compatible-mode") {
		return value + "/v1"
	}
	return value
}
