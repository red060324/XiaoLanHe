package usecase

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"github.com/red060324/XiaoLanHe/internal/adminobs/entity"
)

const (
	DefaultProbeTimeout        = 1500 * time.Millisecond
	DefaultProbeOverallTimeout = 2 * time.Second
	DefaultHealthCacheTTL      = 10 * time.Second
)

type NamedProbe struct {
	Name  string
	Check func(context.Context) error
}

type MetricsReader interface {
	Snapshot() entity.MetricsSnapshot
}

type RedisPoolReader interface {
	PoolStats() entity.RedisPoolSummary
}

type LogReader interface {
	QueryLogs(filter entity.LogFilter) entity.LogPage
	LogStats() (buffered, capacity int, dropped uint64, estimatedBytes int)
}

type TraceReader interface {
	ListTraces(filter entity.TraceFilter) entity.TracePage
	GetTrace(traceID string) (entity.TraceDetail, bool)
	TraceStats() (buffered, capacity, inflight int, dropped uint64, estimatedBytes int)
}

type probeFlight struct {
	done    chan struct{}
	results []entity.DependencyHealth
}

type Config struct {
	OTelExportEnabled bool
	ProbeTimeout      time.Duration
	OverallTimeout    time.Duration
	CacheTTL          time.Duration
	Now               func() time.Time
}

type Service struct {
	metrics           MetricsReader
	redisPool         RedisPoolReader
	logs              LogReader
	traces            TraceReader
	probes            []NamedProbe
	otelExportEnabled bool
	probeTimeout      time.Duration
	overallTimeout    time.Duration
	cacheTTL          time.Duration
	now               func() time.Time

	mu       sync.Mutex
	cached   []entity.DependencyHealth
	cachedAt time.Time
	hasCache bool
	flight   *probeFlight
}

func NewService(metrics MetricsReader, redisPool RedisPoolReader, logs LogReader, traces TraceReader, probes []NamedProbe, cfg Config) *Service {
	probeTimeout := cfg.ProbeTimeout
	if probeTimeout <= 0 {
		probeTimeout = DefaultProbeTimeout
	}
	overallTimeout := cfg.OverallTimeout
	if overallTimeout <= 0 {
		overallTimeout = DefaultProbeOverallTimeout
	}
	cacheTTL := cfg.CacheTTL
	if cacheTTL <= 0 {
		cacheTTL = DefaultHealthCacheTTL
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	copiedProbes := append([]NamedProbe(nil), probes...)
	return &Service{
		metrics:           metrics,
		redisPool:         redisPool,
		logs:              logs,
		traces:            traces,
		probes:            copiedProbes,
		otelExportEnabled: cfg.OTelExportEnabled,
		probeTimeout:      probeTimeout,
		overallTimeout:    overallTimeout,
		cacheTTL:          cacheTTL,
		now:               nowFn,
	}
}

func (s *Service) GetOverview(ctx context.Context) (entity.Overview, error) {
	if err := ctx.Err(); err != nil {
		return entity.Overview{}, err
	}
	deps, err := s.probeDependencies(ctx)
	if err != nil {
		return entity.Overview{}, err
	}

	var metricsSnap entity.MetricsSnapshot
	if s.metrics != nil {
		metricsSnap = s.metrics.Snapshot()
	}
	var redisStats entity.RedisPoolSummary
	if s.redisPool != nil {
		redisStats = s.redisPool.PoolStats()
	}
	buffers := entity.BufferSummary{
		OTelExportEnabled: s.otelExportEnabled,
	}
	if s.logs != nil {
		buffers.LogsBuffered, buffers.LogsCapacity, buffers.LogsDropped, buffers.LogsEstimatedBytes = s.logs.LogStats()
	}
	if s.traces != nil {
		buffers.TracesBuffered, buffers.TracesCapacity, buffers.TracesInflight, buffers.TracesDropped, buffers.TracesEstimatedBytes = s.traces.TraceStats()
	}

	return entity.Overview{
		GeneratedAt:  s.now().UTC(),
		Dependencies: deps,
		HTTP:         metricsSnap.HTTP,
		Postgres:     metricsSnap.Postgres,
		Redis:        redisStats,
		LightRAG:     metricsSnap.LightRAG,
		Assistant:    metricsSnap.Assistant,
		Model:        metricsSnap.Model,
		AIUsage:      metricsSnap.AIUsage,
		Runtime:      metricsSnap.Runtime,
		Buffers:      buffers,
	}, nil
}

func (s *Service) ListLogs(ctx context.Context, filter entity.LogFilter) (entity.LogPage, error) {
	if err := ctx.Err(); err != nil {
		return entity.LogPage{}, err
	}
	if s.logs == nil {
		return entity.LogPage{}, nil
	}
	return s.logs.QueryLogs(filter), nil
}

func (s *Service) ListTraces(ctx context.Context, filter entity.TraceFilter) (entity.TracePage, error) {
	if err := ctx.Err(); err != nil {
		return entity.TracePage{}, err
	}
	if s.traces == nil {
		return entity.TracePage{}, nil
	}
	return s.traces.ListTraces(filter), nil
}

func (s *Service) GetTrace(ctx context.Context, traceID string) (entity.TraceDetail, error) {
	if err := ctx.Err(); err != nil {
		return entity.TraceDetail{}, err
	}
	cleanID, err := entity.ValidateTraceID(traceID)
	if err != nil {
		return entity.TraceDetail{}, err
	}
	if s.traces == nil {
		return entity.TraceDetail{}, entity.ErrNotFound
	}
	detail, ok := s.traces.GetTrace(cleanID)
	if !ok {
		return entity.TraceDetail{}, entity.ErrNotFound
	}
	return detail, nil
}

func (s *Service) probeDependencies(ctx context.Context) ([]entity.DependencyHealth, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(s.probes) == 0 {
		return nil, nil
	}

	now := s.now()
	s.mu.Lock()
	if s.hasCache && now.Sub(s.cachedAt) < s.cacheTTL {
		copied := cloneDependencies(s.cached)
		s.mu.Unlock()
		return copied, nil
	}
	if s.flight != nil {
		flight := s.flight
		s.mu.Unlock()
		select {
		case <-flight.done:
			return cloneDependencies(flight.results), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	flight := &probeFlight{done: make(chan struct{})}
	s.flight = flight
	s.mu.Unlock()

	go func() {
		// Isolate shared probe execution from a single caller's cancellation
		// so peer requests waiting on the same singleflight group complete cleanly.
		probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.overallTimeout)
		defer cancel()

		results := s.runProbes(probeCtx)
		checkedAt := s.now().UTC()

		s.mu.Lock()
		s.cached = cloneDependencies(results)
		s.cachedAt = checkedAt
		s.hasCache = true
		s.flight = nil
		s.mu.Unlock()

		flight.results = results
		close(flight.done)
	}()

	select {
	case <-flight.done:
		return cloneDependencies(flight.results), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) runProbes(overallCtx context.Context) []entity.DependencyHealth {
	type indexedResult struct {
		idx int
		res entity.DependencyHealth
	}
	results := make([]entity.DependencyHealth, len(s.probes))
	ch := make(chan indexedResult, len(s.probes))

	for i, probe := range s.probes {
		i, probe := i, probe
		go func() {
			started := s.now()
			pCtx, cancel := context.WithTimeout(overallCtx, s.probeTimeout)
			defer cancel()

			err := safeRunProbe(pCtx, probe.Check)
			latencyMs := math.Round(float64(s.now().Sub(started).Microseconds())/10.0) / 100.0
			if latencyMs < 0 {
				latencyMs = 0
			}
			checkedAt := s.now().UTC()
			if err == nil {
				ch <- indexedResult{
					idx: i,
					res: entity.DependencyHealth{
						Name:      probe.Name,
						Status:    "ok",
						LatencyMs: latencyMs,
						CheckedAt: checkedAt,
					},
				}
				return
			}
			ch <- indexedResult{
				idx: i,
				res: entity.DependencyHealth{
					Name:       probe.Name,
					Status:     "unavailable",
					LatencyMs:  latencyMs,
					ErrorClass: classifyProbeError(err, pCtx.Err(), overallCtx.Err()),
					CheckedAt:  checkedAt,
				},
			}
		}()
	}

	received := make([]bool, len(s.probes))
	for range s.probes {
		select {
		case item := <-ch:
			results[item.idx] = item.res
			received[item.idx] = true
		case <-overallCtx.Done():
			checkedAt := s.now().UTC()
			for idx, probe := range s.probes {
				if !received[idx] {
					results[idx] = entity.DependencyHealth{
						Name:       probe.Name,
						Status:     "unavailable",
						LatencyMs:  float64(s.overallTimeout.Milliseconds()),
						ErrorClass: "deadline",
						CheckedAt:  checkedAt,
					}
				}
			}
			return results
		}
	}
	return results
}

func safeRunProbe(ctx context.Context, fn func(context.Context) error) (err error) {
	if fn == nil {
		return errors.New("probe unavailable")
	}
	defer func() {
		if recover() != nil {
			err = errors.New("probe panicked")
		}
	}()
	return fn(ctx)
}

func classifyProbeError(err, probeCtxErr, overallCtxErr error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(probeCtxErr, context.DeadlineExceeded) || errors.Is(overallCtxErr, context.DeadlineExceeded) {
		return "deadline"
	}
	return "unavailable"
}

func cloneDependencies(in []entity.DependencyHealth) []entity.DependencyHealth {
	if len(in) == 0 {
		return nil
	}
	out := make([]entity.DependencyHealth, len(in))
	copy(out, in)
	return out
}
