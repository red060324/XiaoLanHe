package graphiti

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

const (
	minAPIKeyLen         = 32
	defaultHTTPTimeout   = 20 * time.Second
	defaultQueryTimeout  = 6 * time.Second
	defaultIngestTimeout = 180 * time.Second
	maxBatchPerIngest    = 3
	maxSidecarBodyBytes  = 4 << 20
)

// Config configures the composite Graphiti + PG TruthStore knowledge provider.
type Config struct {
	BaseURL            string
	APIKey             string
	AllowInsecure      bool
	Timeout            time.Duration
	QueryTimeout       time.Duration
	IngestTimeout      time.Duration
	HTTPClient         *http.Client
	Metrics            *platformmetrics.Registry
	SearchCache        SearchCache
	SearchCacheEnabled bool
	SearchCacheTTL     time.Duration
	VersionCacheTTL    time.Duration
}

// Client implements knowledgeuc.Provider, GraphProvider, and ScopedGraphProvider
// using PostgreSQL as the document/chapter truth store and the Graphiti 1.0 +
// FalkorDB FastAPI sidecar as the physical game-partitioned graph engine.
type Client struct {
	baseURL            string
	apiKey             string
	timeout            time.Duration
	queryTimeout       time.Duration
	ingestTimeout      time.Duration
	httpClient         *http.Client
	store              knowledgeuc.TruthStore
	metrics            *platformmetrics.Registry
	searchCache        SearchCache
	searchCacheEnabled bool
	searchCacheTTL     time.Duration
	versionCacheTTL    time.Duration
	now                func() time.Time

	versionMu       sync.Mutex
	versionEpoch    uint64
	cachedVersion   string
	cachedVersionAt time.Time

	searchFlightMu sync.Mutex
	searchFlights  map[string]*inflightSearch

	queue      chan string
	workerCtx  context.Context
	cancelWork context.CancelFunc
	wg         sync.WaitGroup
	mu         sync.Mutex
	closed     bool
	ingestDone sync.Map // optional hook/tracking
}

var (
	_ knowledgeuc.Provider            = (*Client)(nil)
	_ knowledgeuc.GraphProvider       = (*Client)(nil)
	_ knowledgeuc.ScopedGraphProvider = (*Client)(nil)
)

func NewClient(cfg Config, store knowledgeuc.TruthStore) (*Client, error) {
	if store == nil {
		return nil, fmt.Errorf("%w: truth store is required", entity.ErrInvalidInput)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	parsed, err := url.ParseRequestURI(baseURL)
	if err != nil || !parsed.IsAbs() || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("%w: invalid Graphiti base URL", entity.ErrInvalidInput)
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && cfg.AllowInsecure) {
		return nil, fmt.Errorf("%w: Graphiti base URL must use https unless AllowInsecure=true", entity.ErrInvalidInput)
	}
	apiKey := strings.TrimSpace(cfg.APIKey)
	if len(apiKey) < minAPIKeyLen {
		return nil, fmt.Errorf("%w: Graphiti API key must be at least %d characters", entity.ErrInvalidInput, minAPIKeyLen)
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	queryTimeout := cfg.QueryTimeout
	if queryTimeout <= 0 {
		queryTimeout = defaultQueryTimeout
	}
	ingestTimeout := cfg.IngestTimeout
	if ingestTimeout <= 0 {
		ingestTimeout = defaultIngestTimeout
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: max(timeout, ingestTimeout)}
	}
	reg := cfg.Metrics
	if reg == nil {
		reg = platformmetrics.Default()
	}
	searchCacheTTL := cfg.SearchCacheTTL
	if searchCacheTTL <= 0 {
		searchCacheTTL = defaultSearchCacheTTL
	}
	versionCacheTTL := cfg.VersionCacheTTL
	if versionCacheTTL <= 0 {
		versionCacheTTL = defaultKBVersionCacheTTL
	}
	workerCtx, cancel := context.WithCancel(context.Background())
	c := &Client{
		baseURL:            baseURL,
		apiKey:             apiKey,
		timeout:            timeout,
		queryTimeout:       queryTimeout,
		ingestTimeout:      ingestTimeout,
		httpClient:         hc,
		store:              store,
		metrics:            reg,
		searchCache:        cfg.SearchCache,
		searchCacheEnabled: cfg.SearchCacheEnabled,
		searchCacheTTL:     searchCacheTTL,
		versionCacheTTL:    versionCacheTTL,
		now:                time.Now,
		searchFlights:      make(map[string]*inflightSearch),
		queue:              make(chan string, 128),
		workerCtx:          workerCtx,
		cancelWork:         cancel,
	}
	c.wg.Add(1)
	go c.runWorker()
	return c, nil
}

// RecoverStaleProcessing marks crash-orphaned PENDING/PROCESSING rows as FAILED
// so admins or resumable importers can safely retry without losing progress.
func (c *Client) RecoverStaleProcessing(ctx context.Context) (int64, error) {
	n, err := c.store.RecoverStaleProcessing(ctx)
	if err != nil {
		return 0, err
	}
	if n > 0 {
		slog.WarnContext(ctx, "recovered stale knowledge ingestion documents", "event", "graphiti.recover", "count", n)
	}
	return n, nil
}

// Shutdown drains queued background ingestion work up to ctx's deadline.
func (c *Client) Shutdown(ctx context.Context) error {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		close(c.queue)
	}
	c.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		c.wg.Wait()
	}()
	select {
	case <-done:
		c.cancelWork()
		return nil
	case <-ctx.Done():
		c.cancelWork()
		<-done
		return ctx.Err()
	}
}

func (c *Client) runWorker() {
	defer c.wg.Done()
	for docID := range c.queue {
		if c.workerCtx.Err() != nil {
			return
		}
		c.processDocument(c.workerCtx, docID)
	}
}

func (c *Client) enqueueDocument(docID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return entity.ErrUnavailable
	}
	select {
	case c.queue <- docID:
		return nil
	default:
		return entity.ErrCapacity
	}
}

func (c *Client) metricsRegistry() *platformmetrics.Registry {
	if c.metrics != nil {
		return c.metrics
	}
	return platformmetrics.Default()
}

func (c *Client) refreshDocumentStatusMetrics(ctx context.Context) {
	counts, err := c.store.CountDocumentsByStatus(ctx)
	if err != nil {
		slog.WarnContext(ctx, "count knowledge document statuses failed", "event", "graphiti.metrics.doc_counts_failed")
		return
	}
	c.metricsRegistry().SetLightRAGDocumentStatuses(counts)
}

func classifySidecarOutcome(parentCtx, reqCtx context.Context, statusCode int, callErr error) string {
	if errors.Is(parentCtx.Err(), context.Canceled) || errors.Is(callErr, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(parentCtx.Err(), context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) || errors.Is(callErr, context.DeadlineExceeded) {
		return "deadline"
	}
	if errors.Is(callErr, entity.ErrContract) {
		return "contract"
	}
	if callErr != nil {
		return "unavailable"
	}
	switch {
	case statusCode >= 200 && statusCode < 300:
		return "ok"
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		return "contract"
	case statusCode == http.StatusBadRequest:
		return "invalid_input"
	case statusCode == http.StatusNotFound:
		return "not_found"
	case statusCode == http.StatusConflict:
		return "conflict"
	case statusCode == http.StatusTooManyRequests:
		return "capacity"
	default:
		return "unavailable"
	}
}

func classifyStoreOutcome(parentCtx context.Context, err error) string {
	if err == nil {
		return "ok"
	}
	if errors.Is(parentCtx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(parentCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return "deadline"
	}
	switch {
	case errors.Is(err, entity.ErrInvalidInput):
		return "invalid_input"
	case errors.Is(err, entity.ErrNotFound):
		return "not_found"
	case errors.Is(err, entity.ErrConflict):
		return "conflict"
	case errors.Is(err, entity.ErrCapacity):
		return "capacity"
	case errors.Is(err, entity.ErrContract):
		return "contract"
	default:
		return "unavailable"
	}
}

func wrapSidecarError(op string, parentCtx, reqCtx context.Context, statusCode int, callErr error) error {
	if errors.Is(parentCtx.Err(), context.Canceled) || errors.Is(callErr, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(parentCtx.Err(), context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) || errors.Is(callErr, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if errors.Is(callErr, entity.ErrContract) {
		return fmt.Errorf("%s: %w", op, callErr)
	}
	if callErr != nil {
		return fmt.Errorf("%w: %s: %w", entity.ErrUnavailable, op, callErr)
	}
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		return fmt.Errorf("%w: %s status=%d", entity.ErrContract, op, statusCode)
	}
	return fmt.Errorf("%w: %s status=%d", entity.ErrUnavailable, op, statusCode)
}

func (c *Client) Health(ctx context.Context) (entity.Health, error) {
	started := time.Now()
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var payload struct {
		Status          string   `json:"status"`
		Engine          string   `json:"engine"`
		GraphitiVersion string   `json:"graphiti_version"`
		FalkorDBRSS     int64    `json:"falkordb_rss_bytes"`
		Graphs          []string `json:"graphs"`
	}
	statusCode, err := c.doJSON(reqCtx, http.MethodGet, "/health", nil, &payload, false)
	reg := c.metricsRegistry()
	if err != nil {
		outcome := classifySidecarOutcome(ctx, reqCtx, statusCode, err)
		reg.ObserveLightRAGRequest("health", outcome, time.Since(started))
		reg.SetLightRAGHealth(false, false, false)
		reg.SetLightRAGBackend(true, false, true)
		return entity.Health{}, wrapSidecarError("sidecar health", ctx, reqCtx, statusCode, err)
	}
	if statusCode != http.StatusOK || !strings.EqualFold(payload.Status, "ok") {
		outcome := classifySidecarOutcome(ctx, reqCtx, statusCode, nil)
		if outcome == "ok" {
			outcome = "contract"
		}
		reg.ObserveLightRAGRequest("health", outcome, time.Since(started))
		reg.SetLightRAGHealth(false, false, false)
		reg.SetLightRAGBackend(true, false, true)
		if statusCode == http.StatusOK {
			return entity.Health{}, fmt.Errorf("%w: sidecar health status=%q", entity.ErrContract, payload.Status)
		}
		return entity.Health{}, wrapSidecarError("sidecar health", ctx, reqCtx, statusCode, nil)
	}
	reg.ObserveLightRAGRequest("health", "ok", time.Since(started))
	reg.SetLightRAGHealth(true, false, false)
	reg.SetLightRAGBackend(true, true, true)
	c.refreshDocumentStatusMetrics(ctx)
	return entity.Health{
		CoreVersion:      payload.GraphitiVersion,
		APIVersion:       "graphiti-sidecar-v1",
		Workspace:        "per-game-physical",
		KVStorage:        "PGTruthStore",
		DocStatusStorage: "PGTruthStore",
		VectorStorage:    "FalkorDB",
		GraphStorage:     "FalkorDB",
		ServerMode:       "graphiti",
		Workers:          1,
	}, nil
}

func (c *Client) Create(ctx context.Context, sourceKey, envelope string) (accepted entity.AcceptedDocument, resultErr error) {
	started := time.Now()
	defer func() {
		c.metricsRegistry().ObserveLightRAGRequest("document_create", classifyStoreOutcome(ctx, resultErr), time.Since(started))
	}()
	parsed := ParseEnvelope(envelope)
	docID := StableDocumentID(sourceKey)
	trackID := StableTrackID(sourceKey)
	groupID := GroupIDForGame(parsed.GameCode)
	sum := sha256.Sum256([]byte(envelope))
	shaHex := hex.EncodeToString(sum[:])

	chunks := SplitMarkdownEpisodes(parsed.Title, parsed.Body, DefaultChunkMinRunes, DefaultChunkMaxRunes)
	if len(chunks) == 0 {
		return entity.AcceptedDocument{}, entity.ErrInvalidInput
	}
	episodes := make([]knowledgeuc.TruthEpisode, 0, len(chunks))
	for _, ch := range chunks {
		episodes = append(episodes, knowledgeuc.TruthEpisode{
			DocumentID:   docID,
			SeqIndex:     ch.SeqIndex,
			HeadingPath:  ch.HeadingPath,
			Content:      ch.Content,
			SearchTokens: ch.SearchTokens,
			Status:       knowledgeuc.DocStatusPending,
		})
	}
	title := parsed.Title
	if title == "" {
		title = sourceKey
	}
	sourceType := parsed.SourceType
	if sourceType == "" {
		sourceType = "wiki_guide"
	}

	doc := knowledgeuc.TruthDocument{
		ID:            docID,
		SourceKey:     sourceKey,
		GameCode:      parsed.GameCode,
		GroupID:       groupID,
		SourceType:    sourceType,
		Title:         title,
		RegionCode:    parsed.RegionCode,
		PatchVersion:  parsed.PatchVersion,
		ContentSHA256: shaHex,
		ContentText:   envelope,
		ContentLength: utf8.RuneCountInString(envelope),
		ChunksCount:   len(episodes),
		Status:        knowledgeuc.DocStatusPending,
		TrackID:       trackID,
	}

	stored, replayed, needsIngest, err := c.store.CreateOrGetDocument(ctx, doc, episodes)
	if err != nil {
		return entity.AcceptedDocument{}, err
	}
	if needsIngest {
		if enqErr := c.enqueueDocument(stored.ID); enqErr != nil {
			_ = c.store.FinalizeDocumentStatus(ctx, stored.ID, knowledgeuc.DocStatusFailed, "queue_full")
			return entity.AcceptedDocument{}, enqErr
		}
	}
	return entity.AcceptedDocument{
		TrackID:   stored.TrackID,
		SourceKey: stored.SourceKey,
		Status:    "accepted",
		Replayed:  replayed,
	}, nil
}

func (c *Client) processDocument(ctx context.Context, docID string) {
	doc, err := c.store.GetDocumentByID(ctx, docID)
	if err != nil {
		return
	}
	if err := c.store.MarkDocumentProcessing(ctx, docID); err != nil {
		return
	}
	episodes, err := c.store.ListDocumentEpisodes(ctx, docID)
	if err != nil {
		_ = c.store.FinalizeDocumentStatus(ctx, docID, knowledgeuc.DocStatusFailed, "load_episodes_failed")
		return
	}

	pending := make([]knowledgeuc.TruthEpisode, 0, len(episodes))
	epBySeq := make(map[int]knowledgeuc.TruthEpisode, len(episodes))
	for _, ep := range episodes {
		epBySeq[ep.SeqIndex] = ep
		if !strings.EqualFold(ep.Status, knowledgeuc.DocStatusProcessed) {
			pending = append(pending, ep)
		}
	}
	if len(pending) == 0 {
		if err := c.store.FinalizeDocumentStatus(ctx, docID, knowledgeuc.DocStatusProcessed, ""); err == nil {
			c.invalidateKBVersion(ctx)
		}
		return
	}

	parsed := ParseEnvelope(doc.ContentText)
	mode := "bulk"
	batchSize := maxBatchPerIngest
	if strings.EqualFold(doc.SourceType, "patch_note") {
		mode = "temporal"
		batchSize = 1
	}

	var refTimeStr string
	if parsed.PatchTime != nil {
		refTimeStr = parsed.PatchTime.UTC().Format(time.RFC3339)
	} else {
		refTimeStr = doc.CreatedAt.UTC().Format(time.RFC3339)
	}

	anyFailed := false
	ingestedCount := 0
	for i := 0; i < len(pending); i += batchSize {
		end := i + batchSize
		if end > len(pending) {
			end = len(pending)
		}
		batch := pending[i:end]

		type ingestEpReq struct {
			SeqIndex          int    `json:"seq_index"`
			Name              string `json:"name"`
			Content           string `json:"content"`
			SourceDescription string `json:"source_description"`
			ReferenceTime     string `json:"reference_time"`
		}
		reqBody := struct {
			GameCode   string        `json:"game_code"`
			SourceType string        `json:"source_type"`
			Mode       string        `json:"mode"`
			Episodes   []ingestEpReq `json:"episodes"`
		}{
			GameCode:   doc.GameCode,
			SourceType: doc.SourceType,
			Mode:       mode,
			Episodes:   make([]ingestEpReq, 0, len(batch)),
		}
		for _, ep := range batch {
			reqBody.Episodes = append(reqBody.Episodes, ingestEpReq{
				SeqIndex:          ep.SeqIndex,
				Name:              fmt.Sprintf("%s#%d", doc.ID, ep.SeqIndex),
				Content:           ep.Content,
				SourceDescription: doc.Title,
				ReferenceTime:     refTimeStr,
			})
		}

		var respBody struct {
			Results []struct {
				SeqIndex    int    `json:"seq_index"`
				EpisodeUUID string `json:"episode_uuid"`
				Status      string `json:"status"`
				Error       string `json:"error"`
			} `json:"results"`
		}
		reqCtx, cancel := context.WithTimeout(ctx, c.ingestTimeout)
		statusCode, callErr := c.doJSON(reqCtx, http.MethodPost, "/v1/episodes/ingest", reqBody, &respBody, true)
		cancel()

		if callErr != nil || statusCode != http.StatusOK {
			anyFailed = true
			errMsg := "sidecar_ingest_failed"
			if callErr != nil {
				errMsg = callErr.Error()
			} else {
				errMsg = fmt.Sprintf("sidecar status=%d", statusCode)
			}
			for _, ep := range batch {
				_ = c.store.UpdateEpisodeResult(ctx, ep.ID, knowledgeuc.DocStatusFailed, "", errMsg)
			}
			continue
		}

		seenSeq := make(map[int]bool, len(respBody.Results))
		for _, item := range respBody.Results {
			seenSeq[item.SeqIndex] = true
			ep, ok := epBySeq[item.SeqIndex]
			if !ok {
				continue
			}
			st := strings.ToUpper(strings.TrimSpace(item.Status))
			if st == knowledgeuc.DocStatusProcessed && strings.TrimSpace(item.EpisodeUUID) != "" {
				ingestedCount++
				_ = c.store.UpdateEpisodeResult(ctx, ep.ID, knowledgeuc.DocStatusProcessed, item.EpisodeUUID, "")
			} else {
				anyFailed = true
				_ = c.store.UpdateEpisodeResult(ctx, ep.ID, knowledgeuc.DocStatusFailed, "", item.Error)
			}
		}
		for _, ep := range batch {
			if !seenSeq[ep.SeqIndex] {
				anyFailed = true
				_ = c.store.UpdateEpisodeResult(ctx, ep.ID, knowledgeuc.DocStatusFailed, "", "missing episode ingest result")
			}
		}
	}

	if anyFailed {
		_ = c.store.FinalizeDocumentStatus(ctx, docID, knowledgeuc.DocStatusFailed, "episode_ingest_failed")
		if ingestedCount > 0 {
			c.invalidateKBVersion(ctx)
		}
	} else {
		if err := c.store.FinalizeDocumentStatus(ctx, docID, knowledgeuc.DocStatusProcessed, ""); err == nil {
			c.invalidateKBVersion(ctx)
		}
	}
}

func (c *Client) Track(ctx context.Context, trackID string) (entity.Track, error) {
	started := time.Now()
	tr, err := c.store.GetTrack(ctx, trackID)
	c.metricsRegistry().ObserveLightRAGRequest("document_track", classifyStoreOutcome(ctx, err), time.Since(started))
	return tr, err
}

func (c *Client) List(ctx context.Context, in entity.ListInput) (entity.DocumentList, error) {
	started := time.Now()
	list, err := c.store.ListDocuments(ctx, in)
	c.metricsRegistry().ObserveLightRAGRequest("document_list", classifyStoreOutcome(ctx, err), time.Since(started))
	if err == nil {
		c.refreshDocumentStatusMetrics(ctx)
	}
	return list, err
}

func (c *Client) Delete(ctx context.Context, documentID string) (res entity.DeleteResult, resultErr error) {
	started := time.Now()
	outcome := "ok"
	defer func() {
		c.metricsRegistry().ObserveLightRAGRequest("document_delete", outcome, time.Since(started))
	}()
	doc, err := c.store.GetDocumentByID(ctx, documentID)
	if err != nil {
		outcome = classifyStoreOutcome(ctx, err)
		return entity.DeleteResult{}, err
	}
	status := strings.ToUpper(strings.TrimSpace(doc.Status))
	if status == knowledgeuc.DocStatusPending || status == knowledgeuc.DocStatusProcessing {
		outcome = "conflict"
		return entity.DeleteResult{}, entity.ErrConflict
	}

	episodes, err := c.store.ListDocumentEpisodes(ctx, documentID)
	if err != nil {
		outcome = classifyStoreOutcome(ctx, err)
		return entity.DeleteResult{}, err
	}
	sidecarDeleteAttempted := false
	deletedDoc := false
	defer func() {
		if sidecarDeleteAttempted || deletedDoc {
			c.invalidateKBVersion(ctx)
		}
	}()
	for _, ep := range episodes {
		epUUID := strings.TrimSpace(ep.EpisodeUUID)
		if epUUID == "" {
			continue
		}
		path := fmt.Sprintf("/v1/episodes/%s?game_code=%s", url.PathEscape(epUUID), url.QueryEscape(doc.GameCode))
		reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
		sidecarDeleteAttempted = true
		statusCode, callErr := c.doJSON(reqCtx, http.MethodDelete, path, nil, nil, true)
		if callErr != nil {
			outcome = classifySidecarOutcome(ctx, reqCtx, statusCode, callErr)
			wrapped := wrapSidecarError("delete episode "+epUUID, ctx, reqCtx, statusCode, callErr)
			cancel()
			return entity.DeleteResult{}, wrapped
		}
		if statusCode == http.StatusOK || statusCode == http.StatusNoContent || statusCode == http.StatusNotFound {
			cancel()
			continue
		}
		outcome = classifySidecarOutcome(ctx, reqCtx, statusCode, nil)
		wrapped := wrapSidecarError("delete episode "+epUUID, ctx, reqCtx, statusCode, nil)
		cancel()
		return entity.DeleteResult{}, wrapped
	}

	if err := c.store.DeleteDocument(ctx, documentID); err != nil {
		outcome = classifyStoreOutcome(ctx, err)
		return entity.DeleteResult{}, err
	}
	deletedDoc = true
	c.refreshDocumentStatusMetrics(ctx)
	return entity.DeleteResult{DocumentID: documentID, Status: "deleted"}, nil
}

func (c *Client) Search(ctx context.Context, in entity.SearchInput) (entity.SearchResult, error) {
	totalStarted := time.Now()
	modeLabel := strings.ToLower(strings.TrimSpace(string(in.Mode)))
	if modeLabel == "" {
		modeLabel = string(entity.ModeMix)
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 5
	}
	normQuery := NormalizeSearchCacheQuery(in.Query)
	cacheActive := c.searchCache != nil && c.searchCacheEnabled && normQuery != ""

	if !cacheActive {
		res, _, err := c.searchLive(ctx, in, modeLabel, limit, true)
		return res, err
	}
	if in.BypassCache {
		c.recordCacheOp(ctx, "bypass")
		res, _, err := c.searchLive(ctx, in, modeLabel, limit, true)
		return res, err
	}

	kbVer, verErr := c.CurrentKBVersion(ctx)
	if verErr != nil || strings.TrimSpace(kbVer) == "" {
		c.recordCacheOp(ctx, "error")
		if !telemetry.IsTelemetrySuppressed(ctx) {
			slog.WarnContext(ctx, "graphiti kb version lookup failed; falling back to live search",
				"event", "graphiti.cache.version",
				"error_class", telemetry.ErrorClass(verErr),
			)
		}
		res, _, err := c.searchLive(ctx, in, modeLabel, limit, true)
		return res, err
	}

	includeHistorical := IsHistoricalQuery(in.Query)
	cacheKey := buildSearchCacheKey(kbVer, normQuery, in.GameCode, in.RegionCode, modeLabel, limit, includeHistorical)

	raw, hit, getErr := c.searchCache.Get(ctx, cacheKey)
	if getErr != nil {
		c.recordCacheOp(ctx, "error")
		if !telemetry.IsTelemetrySuppressed(ctx) {
			slog.WarnContext(ctx, "graphiti search cache get failed; falling back to live search",
				"event", "graphiti.cache.get",
				"error_class", telemetry.ErrorClass(getErr),
			)
		}
		res, _, err := c.searchLive(ctx, in, modeLabel, limit, true)
		return res, err
	}
	if hit {
		if items, ok := decodeSearchCachePayload(raw); ok {
			c.recordCacheOp(ctx, "hit")
			if !telemetry.IsTelemetrySuppressed(ctx) {
				c.metricsRegistry().ObserveLightRAGQuery(modeLabel, "ok", time.Since(totalStarted))
			}
			return cloneSearchResult(entity.SearchResult{
				Query:    in.Query,
				Provider: "graphiti",
				Mode:     in.Mode,
				Items:    items,
			}, in.Query), nil
		}
		c.recordCacheOp(ctx, "error")
		if !telemetry.IsTelemetrySuppressed(ctx) {
			slog.WarnContext(ctx, "graphiti search cache payload invalid; falling back to live search",
				"event", "graphiti.cache.decode",
			)
		}
	}

	if err := ctx.Err(); err != nil {
		if !telemetry.IsTelemetrySuppressed(ctx) {
			c.metricsRegistry().ObserveLightRAGQuery(modeLabel, classifyStoreOutcome(ctx, err), time.Since(totalStarted))
		}
		return entity.SearchResult{}, err
	}

	c.recordCacheOp(ctx, "miss")

	c.searchFlightMu.Lock()
	if c.searchFlights == nil {
		c.searchFlights = make(map[string]*inflightSearch)
	}
	if flight, exists := c.searchFlights[cacheKey]; exists {
		c.searchFlightMu.Unlock()
		select {
		case <-flight.done:
			if !telemetry.IsTelemetrySuppressed(ctx) {
				c.metricsRegistry().ObserveLightRAGQuery(modeLabel, flight.queryOutcome, time.Since(totalStarted))
			}
			if flight.err != nil {
				return entity.SearchResult{}, flight.err
			}
			return cloneSearchResult(flight.result, in.Query), nil
		case <-ctx.Done():
			if !telemetry.IsTelemetrySuppressed(ctx) {
				c.metricsRegistry().ObserveLightRAGQuery(modeLabel, classifyStoreOutcome(ctx, ctx.Err()), time.Since(totalStarted))
			}
			return entity.SearchResult{}, ctx.Err()
		}
	}

	flight := &inflightSearch{done: make(chan struct{})}
	c.searchFlights[cacheKey] = flight
	c.searchFlightMu.Unlock()

	go func() {
		defer func() {
			c.searchFlightMu.Lock()
			delete(c.searchFlights, cacheKey)
			c.searchFlightMu.Unlock()
			close(flight.done)
		}()
		liveTimeout := max(c.queryTimeout+2*time.Second, 5*time.Second)
		liveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), liveTimeout)
		defer cancel()

		liveRes, queryOutcome, liveErr := c.searchLive(liveCtx, in, modeLabel, limit, false)
		flight.result = liveRes
		flight.queryOutcome = queryOutcome
		flight.err = liveErr

		if liveErr == nil && !liveRes.Degraded {
			if encoded, ok := encodeSearchCachePayload(liveRes.Items); ok {
				ttl := c.searchCacheTTL
				if len(liveRes.Items) == 0 {
					ttl = c.effectiveEmptyCacheTTL()
				}
				if setErr := c.searchCache.Set(liveCtx, cacheKey, encoded, ttl); setErr != nil {
					c.recordCacheOp(liveCtx, "error")
					if !telemetry.IsTelemetrySuppressed(liveCtx) {
						slog.WarnContext(liveCtx, "graphiti search cache set failed",
							"event", "graphiti.cache.set",
							"error_class", telemetry.ErrorClass(setErr),
						)
					}
				}
			}
		}
	}()

	select {
	case <-flight.done:
		if !telemetry.IsTelemetrySuppressed(ctx) {
			c.metricsRegistry().ObserveLightRAGQuery(modeLabel, flight.queryOutcome, time.Since(totalStarted))
		}
		if flight.err != nil {
			return entity.SearchResult{}, flight.err
		}
		return cloneSearchResult(flight.result, in.Query), nil
	case <-ctx.Done():
		if !telemetry.IsTelemetrySuppressed(ctx) {
			c.metricsRegistry().ObserveLightRAGQuery(modeLabel, classifyStoreOutcome(ctx, ctx.Err()), time.Since(totalStarted))
		}
		return entity.SearchResult{}, ctx.Err()
	}
}

func (c *Client) searchLive(ctx context.Context, in entity.SearchInput, modeLabel string, limit int, recordQueryMetric bool) (entity.SearchResult, string, error) {
	totalStarted := time.Now()
	reg := c.metricsRegistry()
	suppressed := telemetry.IsTelemetrySuppressed(ctx)
	observeRequest := func(op, outcome string, d time.Duration) {
		if !suppressed {
			reg.ObserveLightRAGRequest(op, outcome, d)
		}
	}
	observeQuery := func(outcome string) {
		if recordQueryMetric && !suppressed {
			reg.ObserveLightRAGQuery(modeLabel, outcome, time.Since(totalStarted))
		}
	}

	tokens := ExtractSearchTokens(in.Query, maxQueryTokens)
	rawTerms := ExtractRawQueryTerms(in.Query)

	pgLimit := max(limit*2, 10)
	pgCandidates, err := c.store.SearchEpisodesByTokens(ctx, in.GameCode, tokens, rawTerms, pgLimit)
	if err != nil {
		outcome := classifyStoreOutcome(ctx, err)
		observeRequest("query", outcome, time.Since(totalStarted))
		observeQuery(outcome)
		return entity.SearchResult{}, outcome, err
	}

	groupIDs, listGroupsErr := c.resolveSearchGroupIDs(ctx, in.GameCode, pgCandidates)
	includeHistorical := IsHistoricalQuery(in.Query)

	type pgCandPayload struct {
		EpisodeUUID  string            `json:"episode_uuid"`
		SourceKey    string            `json:"source_key"`
		PatchVersion string            `json:"patch_version"`
		HeadingPath  string            `json:"heading_path"`
		Content      string            `json:"content"`
		Attributes   map[string]string `json:"attributes,omitempty"`
	}
	reqBody := struct {
		Query             string          `json:"query"`
		GroupIDs          []string        `json:"group_ids"`
		Limit             int             `json:"limit"`
		IncludeHistorical bool            `json:"include_historical"`
		PGCandidates      []pgCandPayload `json:"pg_candidates"`
	}{
		Query:             in.Query,
		GroupIDs:          groupIDs,
		Limit:             limit,
		IncludeHistorical: includeHistorical,
		PGCandidates:      make([]pgCandPayload, 0, len(pgCandidates)),
	}
	for _, pc := range pgCandidates {
		reqBody.PGCandidates = append(reqBody.PGCandidates, pgCandPayload{
			EpisodeUUID:  pc.EpisodeUUID,
			SourceKey:    pc.SourceKey,
			PatchVersion: pc.PatchVersion,
			HeadingPath:  pc.HeadingPath,
			Content:      pc.Content,
		})
	}

	var respBody struct {
		Items []struct {
			Kind         string            `json:"kind"`
			Text         string            `json:"text"`
			EpisodeUUID  string            `json:"episode_uuid"`
			EpisodeUUIDs []string          `json:"episode_uuids"`
			SourceKey    string            `json:"source_key"`
			Score        float64           `json:"score"`
			Attributes   map[string]string `json:"attributes"`
		} `json:"items"`
		IncludeHistorical bool `json:"include_historical"`
		RerankDegraded    bool `json:"rerank_degraded"`
	}

	sidecarStarted := time.Now()
	reqCtx, cancel := context.WithTimeout(ctx, c.queryTimeout)
	statusCode, callErr := c.doJSON(reqCtx, http.MethodPost, "/v1/search", reqBody, &respBody, true)
	sidecarDur := time.Since(sidecarStarted)
	sidecarOutcome := classifySidecarOutcome(ctx, reqCtx, statusCode, callErr)
	cancel()

	if callErr != nil || statusCode != http.StatusOK {
		if sidecarOutcome == "ok" {
			sidecarOutcome = "unavailable"
		}
		observeRequest("query", sidecarOutcome, sidecarDur)
		observeQuery(sidecarOutcome)
		if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return entity.SearchResult{}, sidecarOutcome, ctx.Err()
		}
		if !suppressed {
			slog.WarnContext(ctx, "graphiti sidecar search unavailable; degrading to PG exact-term chapters",
				"event", "graphiti.search.degraded_pg",
				"game_code", in.GameCode,
				"status_code", statusCode,
			)
		}
		return c.buildPGDegradedResult(in, pgCandidates, limit), sidecarOutcome, nil
	}
	observeRequest("query", "ok", sidecarDur)

	if respBody.RerankDegraded && !suppressed {
		slog.WarnContext(ctx, "graphiti rerank degraded to deterministic RRF",
			"event", "graphiti.rerank.fallback",
			"game_code", in.GameCode,
		)
	}

	// Collect candidate episode_uuids needing managed SourceKey backfill so knowledge.Service
	// filterEvidenceByGameCode recognizes Graphiti edges/nodes as matched and
	// citations point to real managed source keys.
	uuidsToResolve := make([]string, 0, len(respBody.Items))
	seenUUID := map[string]struct{}{}
	for _, it := range respBody.Items {
		if strings.TrimSpace(it.SourceKey) != "" {
			continue
		}
		for _, u := range candidateEpisodeUUIDs(it.EpisodeUUID, it.EpisodeUUIDs) {
			if _, ok := seenUUID[u]; !ok {
				seenUUID[u] = struct{}{}
				uuidsToResolve = append(uuidsToResolve, u)
			}
		}
	}
	resolvedSources := map[string]knowledgeuc.TruthEpisodeSource{}
	var resolveErr error
	if len(uuidsToResolve) > 0 {
		var m map[string]knowledgeuc.TruthEpisodeSource
		m, resolveErr = c.store.ResolveEpisodeSources(ctx, uuidsToResolve)
		if resolveErr != nil {
			if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				out := classifyStoreOutcome(ctx, ctx.Err())
				observeQuery(out)
				return entity.SearchResult{}, out, ctx.Err()
			}
			if errors.Is(resolveErr, context.Canceled) || errors.Is(resolveErr, context.DeadlineExceeded) {
				out := classifyStoreOutcome(ctx, resolveErr)
				observeQuery(out)
				return entity.SearchResult{}, out, resolveErr
			}
		} else if m != nil {
			resolvedSources = m
		}
	}

	items := make([]entity.Evidence, 0, len(respBody.Items))
	for i, it := range respBody.Items {
		sourceKey := strings.TrimSpace(it.SourceKey)
		refID := strings.TrimSpace(it.EpisodeUUID)
		attrs := make(map[string]string, len(it.Attributes)+2)
		for k, v := range it.Attributes {
			attrs[k] = v
		}
		if sourceKey == "" {
			for _, u := range candidateEpisodeUUIDs(it.EpisodeUUID, it.EpisodeUUIDs) {
				src, ok := resolvedSources[u]
				if !ok || strings.TrimSpace(src.SourceKey) == "" {
					continue
				}
				sourceKey = strings.TrimSpace(src.SourceKey)
				refID = u
				if attrs["patch_version"] == "" && src.PatchVersion != "" {
					attrs["patch_version"] = src.PatchVersion
				}
				break
			}
		}
		items = append(items, entity.Evidence{
			EvidenceID:  fmt.Sprintf("gr-%d", i+1),
			Kind:        strings.ToLower(strings.TrimSpace(it.Kind)),
			Text:        strings.TrimSpace(it.Text),
			SourceKey:   sourceKey,
			ReferenceID: refID,
			Attributes:  attrs,
		})
	}
	if len(items) > limit {
		items = items[:limit]
	}
	observeQuery("ok")
	return entity.SearchResult{
		Query:    in.Query,
		Provider: "graphiti",
		Mode:     in.Mode,
		Items:    items,
		Degraded: respBody.RerankDegraded || resolveErr != nil || listGroupsErr != nil,
	}, "ok", nil
}

func candidateEpisodeUUIDs(primary string, all []string) []string {
	out := make([]string, 0, len(all)+1)
	seen := make(map[string]struct{}, len(all)+1)
	add := func(raw string) {
		u := strings.TrimSpace(raw)
		if u == "" {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	add(primary)
	for _, u := range all {
		add(u)
	}
	return out
}

func (c *Client) resolveSearchGroupIDs(ctx context.Context, gameCode string, pgCandidates []knowledgeuc.TruthEpisodeCandidate) ([]string, error) {
	if strings.TrimSpace(gameCode) != "" {
		return []string{GroupIDForGame(gameCode)}, nil
	}
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	add := func(g string) {
		g = strings.TrimSpace(g)
		if g == "" || seen[g] {
			return
		}
		seen[g] = true
		out = append(out, g)
	}
	for _, pc := range pgCandidates {
		if len(out) >= 3 {
			break
		}
		if pc.GroupID != "" && pc.GroupID != "global" {
			add(pc.GroupID)
		}
	}
	var listErr error
	if len(out) == 0 {
		if active, err := c.store.ListActiveGroupIDs(ctx); err == nil {
			for _, g := range active {
				if len(out) >= 3 {
					break
				}
				if g != "global" {
					add(g)
				}
			}
		} else {
			listErr = err
		}
	}
	add("global")
	return out, listErr
}

func (c *Client) buildPGDegradedResult(in entity.SearchInput, pgCandidates []knowledgeuc.TruthEpisodeCandidate, limit int) entity.SearchResult {
	n := min(len(pgCandidates), limit)
	items := make([]entity.Evidence, 0, n)
	for i := 0; i < n; i++ {
		pc := pgCandidates[i]
		attrs := map[string]string{"degraded_from": "graphiti"}
		if pc.PatchVersion != "" {
			attrs["patch_version"] = pc.PatchVersion
		}
		if pc.HeadingPath != "" {
			attrs["heading_path"] = pc.HeadingPath
		}
		items = append(items, entity.Evidence{
			EvidenceID:  fmt.Sprintf("pg-%d", i+1),
			Kind:        "chunk",
			Text:        pc.Content,
			SourceKey:   pc.SourceKey,
			ReferenceID: pc.EpisodeUUID,
			Attributes:  attrs,
		})
	}
	return entity.SearchResult{
		Query:    in.Query,
		Provider: "graphiti_degraded_pg",
		Mode:     in.Mode,
		Items:    items,
		Degraded: true,
	}
}

func (c *Client) GraphLabels(ctx context.Context) ([]string, error) {
	return c.GraphLabelsScoped(ctx, "")
}

func (c *Client) GraphLabelsScoped(ctx context.Context, gameCode string) ([]string, error) {
	started := time.Now()
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	q := url.Values{}
	if strings.TrimSpace(gameCode) != "" {
		q.Set("game_code", strings.TrimSpace(gameCode))
	}
	q.Set("limit", "500")
	var respBody struct {
		Labels []string `json:"labels"`
	}
	statusCode, err := c.doJSON(reqCtx, http.MethodGet, "/v1/graph/labels?"+q.Encode(), nil, &respBody, true)
	outcome := classifySidecarOutcome(ctx, reqCtx, statusCode, err)
	if err != nil || statusCode != http.StatusOK {
		if outcome == "ok" {
			outcome = "unavailable"
		}
		c.metricsRegistry().ObserveLightRAGRequest("graph_labels", outcome, time.Since(started))
		return nil, wrapSidecarError("graph labels", ctx, reqCtx, statusCode, err)
	}
	c.metricsRegistry().ObserveLightRAGRequest("graph_labels", "ok", time.Since(started))
	return respBody.Labels, nil
}

func (c *Client) Graph(ctx context.Context, in entity.GraphInput) (entity.GraphSnapshot, error) {
	return c.GraphScoped(ctx, in)
}

func (c *Client) GraphScoped(ctx context.Context, in entity.GraphInput) (entity.GraphSnapshot, error) {
	started := time.Now()
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	q := url.Values{}
	if strings.TrimSpace(in.Label) != "" {
		q.Set("label", in.Label)
	}
	if strings.TrimSpace(in.GameCode) != "" {
		q.Set("game_code", in.GameCode)
	}
	if in.MaxDepth > 0 {
		q.Set("max_depth", strconv.Itoa(in.MaxDepth))
	}
	if in.MaxNodes > 0 {
		q.Set("max_nodes", strconv.Itoa(in.MaxNodes))
	}
	if in.IncludeHistorical {
		q.Set("include_historical", "true")
	}

	var respBody struct {
		Label       string `json:"label"`
		IsTruncated bool   `json:"is_truncated"`
		Nodes       []struct {
			ID           string   `json:"id"`
			Label        string   `json:"label"`
			EntityType   string   `json:"entity_type"`
			Descriptions []string `json:"descriptions"`
		} `json:"nodes"`
		Edges []struct {
			ID          string  `json:"id"`
			Source      string  `json:"source"`
			Target      string  `json:"target"`
			Keywords    string  `json:"keywords"`
			Description string  `json:"description"`
			Weight      float64 `json:"weight"`
			ValidAt     string  `json:"valid_at"`
			InvalidAt   string  `json:"invalid_at"`
		} `json:"edges"`
	}
	statusCode, err := c.doJSON(reqCtx, http.MethodGet, "/v1/graph/snapshot?"+q.Encode(), nil, &respBody, true)
	outcome := classifySidecarOutcome(ctx, reqCtx, statusCode, err)
	if err != nil || statusCode != http.StatusOK {
		if outcome == "ok" {
			outcome = "unavailable"
		}
		c.metricsRegistry().ObserveLightRAGRequest("graph_snapshot", outcome, time.Since(started))
		return entity.GraphSnapshot{}, wrapSidecarError("graph snapshot", ctx, reqCtx, statusCode, err)
	}
	c.metricsRegistry().ObserveLightRAGRequest("graph_snapshot", "ok", time.Since(started))
	nodes := make([]entity.GraphNode, 0, len(respBody.Nodes))
	for _, n := range respBody.Nodes {
		nodes = append(nodes, entity.GraphNode{
			ID:           n.ID,
			Label:        n.Label,
			EntityType:   n.EntityType,
			Descriptions: n.Descriptions,
		})
	}
	edges := make([]entity.GraphEdge, 0, len(respBody.Edges))
	for _, e := range respBody.Edges {
		edges = append(edges, entity.GraphEdge{
			ID:          e.ID,
			Source:      e.Source,
			Target:      e.Target,
			Keywords:    e.Keywords,
			Description: e.Description,
			Weight:      e.Weight,
			ValidAt:     strings.TrimSpace(e.ValidAt),
			InvalidAt:   strings.TrimSpace(e.InvalidAt),
		})
	}
	return entity.GraphSnapshot{
		Label:       respBody.Label,
		Nodes:       nodes,
		Edges:       edges,
		IsTruncated: respBody.IsTruncated,
	}, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqPayload any, out any, withAuth bool) (int, error) {
	var body io.Reader
	if reqPayload != nil {
		raw, err := json.Marshal(reqPayload)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return 0, err
	}
	if reqPayload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if withAuth {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, maxSidecarBodyBytes))
	if err != nil {
		return resp.StatusCode, err
	}
	if out != nil && len(rawResp) > 0 && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if err := json.Unmarshal(rawResp, out); err != nil {
			return resp.StatusCode, fmt.Errorf("%w: decode sidecar json: %v", entity.ErrContract, err)
		}
	}
	return resp.StatusCode, nil
}
