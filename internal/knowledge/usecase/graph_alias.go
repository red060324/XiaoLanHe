package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

const (
	MaxGraphAliasEntities    = 5000
	MaxGraphAliasMergeGroups = 300
)

// GraphAliasStore is the cross-boundary repository interface for deterministic
// LightRAG entity alias planning and execution.
type GraphAliasStore interface {
	GraphEntityNames(ctx context.Context) ([]string, error)
	GraphEntitySources(ctx context.Context, name string) (string, error)
	PipelineBusy(ctx context.Context) (bool, error)
	MergeGraphEntities(ctx context.Context, sources []string, target string) error
}

// GraphHealthStore extends GraphAliasStore with read-only entity type probes
// used exclusively by structural graph health diagnostics.
type GraphHealthStore interface {
	GraphAliasStore
	GraphTypeSnapshot(ctx context.Context, maxNodes int) ([]entity.GraphEntityTypeSample, bool, error)
	GraphEntityType(ctx context.Context, name string) (string, error)
}

type GraphAliasOptions struct {
	ReadDelay  time.Duration
	MergeDelay time.Duration
}

type GraphAliasService struct {
	store GraphAliasStore
	opts  GraphAliasOptions
}

type GraphAliasApplyResult struct {
	PlanDigest       string                        `json:"planDigest"`
	PlannedGroups    int                           `json:"plannedGroups"`
	CompletedGroups  int                           `json:"completedGroups"`
	CompletedSources int                           `json:"completedSources"`
	FailedAction     *entity.GraphAliasMergeAction `json:"failedAction,omitempty"`
}

func NewGraphAliasService(store GraphAliasStore, opts GraphAliasOptions) *GraphAliasService {
	return &GraphAliasService{store: store, opts: opts}
}

func (s *GraphAliasService) Plan(ctx context.Context, overrides *entity.GraphAliasOverrideFile) (entity.GraphAliasPlan, error) {
	if s == nil || s.store == nil {
		return entity.GraphAliasPlan{}, entity.ErrUnavailable
	}
	names, err := s.store.GraphEntityNames(ctx)
	if err != nil {
		return entity.GraphAliasPlan{}, err
	}
	if len(names) > MaxGraphAliasEntities {
		return entity.GraphAliasPlan{}, fmt.Errorf("%w: %d entities exceed max %d", entity.ErrCapacity, len(names), MaxGraphAliasEntities)
	}
	return s.planWithNames(ctx, names, overrides)
}

func (s *GraphAliasService) planWithNames(ctx context.Context, names []string, overrides *entity.GraphAliasOverrideFile) (entity.GraphAliasPlan, error) {
	candidates := entity.GraphAliasCandidateNames(names, overrides)
	records := make([]entity.GraphEntityRecord, 0, len(candidates))
	for i, name := range candidates {
		if err := ctx.Err(); err != nil {
			return entity.GraphAliasPlan{}, err
		}
		sourceKey, err := s.store.GraphEntitySources(ctx, name)
		if err != nil {
			return entity.GraphAliasPlan{}, fmt.Errorf("fetch sources for %q: %w", name, err)
		}
		records = append(records, entity.GraphEntityRecord{Name: name, SourceKey: sourceKey})
		if i+1 < len(candidates) && s.opts.ReadDelay > 0 {
			if err := sleepWithContext(ctx, s.opts.ReadDelay); err != nil {
				return entity.GraphAliasPlan{}, err
			}
		}
	}
	return entity.PlanGraphAliasMerges(records, overrides, len(names)), nil
}

// Health performs a strictly read-only structural health audit grounded on the
// full entity label list. Default mode uses a bounded /graphs?label=* snapshot
// (marking typeTruncated honestly); fullTypeScan probes every node serially
// subject to MaxGraphAliasEntities and context cancellation.
func (s *GraphAliasService) Health(ctx context.Context, overrides *entity.GraphAliasOverrideFile, fullTypeScan bool) (entity.GraphHealthReport, error) {
	if s == nil || s.store == nil {
		return entity.GraphHealthReport{}, entity.ErrUnavailable
	}
	hs, ok := s.store.(GraphHealthStore)
	if !ok {
		return entity.GraphHealthReport{}, entity.ErrUnavailable
	}
	names, err := hs.GraphEntityNames(ctx)
	if err != nil {
		return entity.GraphHealthReport{}, err
	}
	if len(names) > MaxGraphAliasEntities {
		return entity.GraphHealthReport{}, fmt.Errorf("%w: %d entities exceed max %d", entity.ErrCapacity, len(names), MaxGraphAliasEntities)
	}
	plan, err := s.planWithNames(ctx, names, overrides)
	if err != nil {
		return entity.GraphHealthReport{}, err
	}

	var (
		samples   []entity.GraphEntityTypeSample
		truncated bool
	)
	if fullTypeScan {
		seen := make(map[string]bool, len(names))
		unique := make([]string, 0, len(names))
		for _, raw := range names {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" || seen[trimmed] {
				continue
			}
			seen[trimmed] = true
			unique = append(unique, trimmed)
		}
		samples = make([]entity.GraphEntityTypeSample, 0, len(unique))
		for i, name := range unique {
			if err := ctx.Err(); err != nil {
				return entity.GraphHealthReport{}, err
			}
			typ, err := hs.GraphEntityType(ctx, name)
			if err != nil {
				return entity.GraphHealthReport{}, fmt.Errorf("fetch entity type for %q: %w", name, err)
			}
			samples = append(samples, entity.GraphEntityTypeSample{Name: name, EntityType: typ})
			if i+1 < len(unique) && s.opts.ReadDelay > 0 {
				if err := sleepWithContext(ctx, s.opts.ReadDelay); err != nil {
					return entity.GraphHealthReport{}, err
				}
			}
		}
		truncated = false
	} else {
		samples, truncated, err = hs.GraphTypeSnapshot(ctx, 1000)
		if err != nil {
			return entity.GraphHealthReport{}, fmt.Errorf("fetch type snapshot: %w", err)
		}
	}
	return entity.EvaluateGraphHealth(names, plan, samples, truncated), nil
}

func (s *GraphAliasService) Apply(ctx context.Context, overrides *entity.GraphAliasOverrideFile, expectPlan string) (GraphAliasApplyResult, error) {
	if s == nil || s.store == nil {
		return GraphAliasApplyResult{}, entity.ErrUnavailable
	}
	wantDigest := strings.TrimSpace(expectPlan)
	if wantDigest == "" {
		return GraphAliasApplyResult{}, fmt.Errorf("%w: expect-plan digest is required for apply", entity.ErrInvalidInput)
	}
	plan, err := s.Plan(ctx, overrides)
	if err != nil {
		return GraphAliasApplyResult{}, err
	}
	res := GraphAliasApplyResult{
		PlanDigest:    plan.PlanDigest,
		PlannedGroups: len(plan.Merges),
	}
	if plan.PlanDigest != wantDigest {
		return res, fmt.Errorf("%w: plan digest mismatch (got %s, expected %s)", entity.ErrConflict, plan.PlanDigest, wantDigest)
	}
	if len(plan.Merges) > MaxGraphAliasMergeGroups {
		return res, fmt.Errorf("%w: %d merge groups exceed max %d", entity.ErrCapacity, len(plan.Merges), MaxGraphAliasMergeGroups)
	}
	busy, err := s.store.PipelineBusy(ctx)
	if err != nil {
		return res, fmt.Errorf("check pipeline status: %w", err)
	}
	if busy {
		return res, fmt.Errorf("%w: LightRAG pipeline is busy or requires recovery", entity.ErrConflict)
	}

	for i, action := range plan.Merges {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		started := time.Now()
		if err := s.store.MergeGraphEntities(ctx, action.Sources, action.Target); err != nil {
			failed := action
			res.FailedAction = &failed
			slog.ErrorContext(ctx, "graph alias merge failed",
				"event", "knowledge.graph_alias_merge",
				"game", action.Game, "target", action.Target,
				"source_count", len(action.Sources), "category", action.Category,
				"latency_ms", time.Since(started).Milliseconds(), "outcome", "error", "error", err)
			return res, err
		}
		res.CompletedGroups++
		res.CompletedSources += len(action.Sources)
		slog.InfoContext(ctx, "graph alias merge completed",
			"event", "knowledge.graph_alias_merge",
			"game", action.Game, "target", action.Target,
			"source_count", len(action.Sources), "category", action.Category,
			"latency_ms", time.Since(started).Milliseconds(), "outcome", "ok")
		if i+1 < len(plan.Merges) && s.opts.MergeDelay > 0 {
			if err := sleepWithContext(ctx, s.opts.MergeDelay); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

var _ = errors.Is
