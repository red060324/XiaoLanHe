package usecase

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

type fakeGraphAliasStore struct {
	sources       map[string]string
	busy          bool
	busyErr       error
	failOnTarget  string
	failErr       error
	fetchedNames  []string
	mergeCalls    []mergeCall
	cancelOnMerge int
	cancelFunc    context.CancelFunc
}

type mergeCall struct {
	sources []string
	target  string
}

func (f *fakeGraphAliasStore) GraphEntityNames(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(f.sources))
	for k := range f.sources {
		names = append(names, k)
	}
	sort.Strings(names)
	return names, nil
}

func (f *fakeGraphAliasStore) GraphEntitySources(ctx context.Context, name string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f.fetchedNames = append(f.fetchedNames, name)
	src, ok := f.sources[name]
	if !ok {
		return "", entity.ErrNotFound
	}
	return src, nil
}

func (f *fakeGraphAliasStore) PipelineBusy(ctx context.Context) (bool, error) {
	if f.busyErr != nil {
		return false, f.busyErr
	}
	return f.busy, nil
}

func (f *fakeGraphAliasStore) MergeGraphEntities(ctx context.Context, sources []string, target string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.failOnTarget != "" && target == f.failOnTarget {
		return f.failErr
	}
	f.mergeCalls = append(f.mergeCalls, mergeCall{sources: append([]string(nil), sources...), target: target})
	for _, s := range sources {
		delete(f.sources, s)
	}
	if f.cancelOnMerge > 0 && len(f.mergeCalls) == f.cancelOnMerge && f.cancelFunc != nil {
		f.cancelFunc()
	}
	return nil
}

func testGameSrc(game, ch string) string {
	return "xlh-g-" + game + "-" + strings.Repeat(ch, 64) + ".txt"
}

func TestGraphAliasService(t *testing.T) {
	t.Run("preview performs zero writes and skips unrelated unique entities", func(t *testing.T) {
		store := &fakeGraphAliasStore{
			sources: map[string]string{
				"玛莲妮亚(Malenia)":                    testGameSrc("elden-ring", "a"),
				"玛莲妮亚(Malenia, Blade of Miquella)": testGameSrc("elden-ring", "a"),
				"无关实体一":                            testGameSrc("elden-ring", "b"),
				"无关实体二(Unique)":                    testGameSrc("hades", "c"),
			},
		}
		svc := NewGraphAliasService(store, GraphAliasOptions{})
		plan, err := svc.Plan(context.Background(), nil)
		if err != nil {
			t.Fatalf("Plan err=%v", err)
		}
		if len(store.mergeCalls) != 0 || len(plan.Merges) != 1 {
			t.Fatalf("merges=%+v calls=%d", plan.Merges, len(store.mergeCalls))
		}
		if len(store.fetchedNames) != 2 {
			t.Fatalf("expected only 2 candidate fetches (skipping unrelated unique entities), fetched=%v", store.fetchedNames)
		}
	})

	t.Run("empty digest, wrong digest, plan drift, and busy pipeline perform zero writes", func(t *testing.T) {
		store := &fakeGraphAliasStore{
			sources: map[string]string{
				"玛莲妮亚(Malenia)":                    testGameSrc("elden-ring", "a"),
				"玛莲妮亚(Malenia, Blade of Miquella)": testGameSrc("elden-ring", "a"),
			},
		}
		svc := NewGraphAliasService(store, GraphAliasOptions{})
		plan, err := svc.Plan(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}

		// Empty digest -> zero writes.
		if _, err := svc.Apply(context.Background(), nil, ""); !errors.Is(err, entity.ErrInvalidInput) {
			t.Fatalf("empty digest want ErrInvalidInput, got %v", err)
		}
		// Wrong digest -> zero writes.
		if _, err := svc.Apply(context.Background(), nil, "deadbeef"); !errors.Is(err, entity.ErrConflict) {
			t.Fatalf("wrong digest want ErrConflict, got %v", err)
		}
		// Busy pipeline -> zero writes.
		store.busy = true
		if _, err := svc.Apply(context.Background(), nil, plan.PlanDigest); !errors.Is(err, entity.ErrConflict) {
			t.Fatalf("busy want ErrConflict, got %v", err)
		}
		store.busy = false
		// Plan drift after preview -> zero writes.
		store.sources["义体"] = testGameSrc("cyberpunk-2077", "b")
		store.sources["义体(Cyberware)"] = testGameSrc("cyberpunk-2077", "b")
		if _, err := svc.Apply(context.Background(), nil, plan.PlanDigest); !errors.Is(err, entity.ErrConflict) {
			t.Fatalf("plan drift want ErrConflict, got %v", err)
		}
		if len(store.mergeCalls) != 0 {
			t.Fatalf("expected 0 writes across all guard rejections, got %d", len(store.mergeCalls))
		}
	})

	t.Run("mid-run failure stops immediately, reports progress, and rerun merges only remaining groups", func(t *testing.T) {
		store := &fakeGraphAliasStore{
			sources: map[string]string{
				"义体":            testGameSrc("cyberpunk-2077", "a"),
				"义体(Cyberware)": testGameSrc("cyberpunk-2077", "a"),
				"玛莲妮亚(Malenia)": testGameSrc("elden-ring", "b"),
				"玛莲妮亚(Malenia, Blade of Miquella)": testGameSrc("elden-ring", "b"),
			},
			failOnTarget: "玛莲妮亚(Malenia)",
			failErr:      entity.ErrUnavailable,
		}
		svc := NewGraphAliasService(store, GraphAliasOptions{})
		p1, err := svc.Plan(context.Background(), nil)
		if err != nil || len(p1.Merges) != 2 {
			t.Fatalf("p1=%+v err=%v", p1, err)
		}
		res1, err := svc.Apply(context.Background(), nil, p1.PlanDigest)
		if !errors.Is(err, entity.ErrUnavailable) || res1.CompletedGroups != 1 || res1.FailedAction == nil || res1.FailedAction.Target != "玛莲妮亚(Malenia)" {
			t.Fatalf("res1=%+v err=%v", res1, err)
		}
		// Clear failure, re-preview to obtain new digest, then rerun only remaining group.
		store.failOnTarget = ""
		p2, err := svc.Plan(context.Background(), nil)
		if err != nil || len(p2.Merges) != 1 || p2.Merges[0].Target != "玛莲妮亚(Malenia)" {
			t.Fatalf("p2=%+v err=%v", p2, err)
		}
		res2, err := svc.Apply(context.Background(), nil, p2.PlanDigest)
		if err != nil || res2.CompletedGroups != 1 {
			t.Fatalf("res2=%+v err=%v", res2, err)
		}
		if len(store.mergeCalls) != 2 {
			t.Fatalf("expected exactly 2 total merge calls across both runs, got %d", len(store.mergeCalls))
		}
	})

	t.Run("full merge lone surviving target with loaded overrides fetches override target and marks already_satisfied", func(t *testing.T) {
		ov := &entity.GraphAliasOverrideFile{
			Version: 1,
			Groups: []entity.GraphAliasOverrideGroup{{
				Game:   "black-myth-wukong",
				Names:  []string{"劈棍", "劈棍(Smash Stance)", "劈棍(Splitting Staff)"},
				Merges: []entity.GraphAliasMergeSpec{{Target: "劈棍", Sources: []string{"劈棍(Smash Stance)", "劈棍(Splitting Staff)"}}},
			}},
		}
		store := &fakeGraphAliasStore{
			sources: map[string]string{
				"劈棍":       testGameSrc("black-myth-wukong", "a"),
				"无关实体甲":    testGameSrc("elden-ring", "b"),
				"无关实体乙(X)": testGameSrc("hades", "c"),
			},
		}
		svc := NewGraphAliasService(store, GraphAliasOptions{})
		plan, err := svc.Plan(context.Background(), ov)
		if err != nil {
			t.Fatalf("Plan err=%v", err)
		}
		if len(plan.Merges) != 0 || len(plan.InvalidOverrides) != 0 || len(plan.ResolvedGroups) != 1 || plan.ResolvedGroups[0].Status != entity.GraphAliasStatusAlreadySatisfied {
			t.Fatalf("plan=%+v", plan)
		}
		if len(store.fetchedNames) != 1 || store.fetchedNames[0] != "劈棍" {
			t.Fatalf("expected only override target 劈棍 fetched (skipping unrelated unique entities), got %v", store.fetchedNames)
		}
	})

	t.Run("capacity caps reject >5000 entities and >300 merge groups with zero writes", func(t *testing.T) {
		big := make(map[string]string, MaxGraphAliasEntities+1)
		for i := 0; i <= MaxGraphAliasEntities; i++ {
			big[fmt.Sprintf("E%05d", i)] = testGameSrc("elden-ring", "a")
		}
		svcBig := NewGraphAliasService(&fakeGraphAliasStore{sources: big}, GraphAliasOptions{})
		if _, err := svcBig.Plan(context.Background(), nil); !errors.Is(err, entity.ErrCapacity) {
			t.Fatalf(">5000 entities want ErrCapacity, got %v", err)
		}

		manyGroups := make(map[string]string, (MaxGraphAliasMergeGroups+1)*2)
		for i := 0; i <= MaxGraphAliasMergeGroups; i++ {
			base := fmt.Sprintf("实体%04d", i)
			manyGroups[base] = testGameSrc("elden-ring", "a")
			manyGroups[base+"(Alias)"] = testGameSrc("elden-ring", "a")
		}
		storeMany := &fakeGraphAliasStore{sources: manyGroups}
		svcMany := NewGraphAliasService(storeMany, GraphAliasOptions{})
		p, err := svcMany.Plan(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svcMany.Apply(context.Background(), nil, p.PlanDigest); !errors.Is(err, entity.ErrCapacity) {
			t.Fatalf(">300 merge groups want ErrCapacity, got %v", err)
		}
		if len(storeMany.mergeCalls) != 0 {
			t.Fatalf("expected 0 writes on capacity rejection, got %d", len(storeMany.mergeCalls))
		}
	})

	t.Run("context cancellation stops cleanly between groups", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		store := &fakeGraphAliasStore{
			sources: map[string]string{
				"义体":            testGameSrc("cyberpunk-2077", "a"),
				"义体(Cyberware)": testGameSrc("cyberpunk-2077", "a"),
				"玛莲妮亚(Malenia)": testGameSrc("elden-ring", "b"),
				"玛莲妮亚(Malenia, Blade of Miquella)": testGameSrc("elden-ring", "b"),
			},
			cancelOnMerge: 1,
			cancelFunc:    cancel,
		}
		svc := NewGraphAliasService(store, GraphAliasOptions{})
		p, err := svc.Plan(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := svc.Apply(ctx, nil, p.PlanDigest)
		if !errors.Is(err, context.Canceled) || res.CompletedGroups != 1 || len(store.mergeCalls) != 1 {
			t.Fatalf("res=%+v err=%v calls=%d", res, err, len(store.mergeCalls))
		}
	})
}

type fakeGraphHealthStore struct {
	*fakeGraphAliasStore
	types             map[string]string
	snapshotLimit     int
	snapshotTruncated bool
	typeFetches       int
	cancelAfterTypes  int
	cancelFunc        context.CancelFunc
}

func (f *fakeGraphHealthStore) GraphTypeSnapshot(ctx context.Context, maxNodes int) ([]entity.GraphEntityTypeSample, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	names, _ := f.GraphEntityNames(ctx)
	limit := len(names)
	truncated := f.snapshotTruncated
	if f.snapshotLimit > 0 && limit > f.snapshotLimit {
		limit = f.snapshotLimit
		truncated = true
	}
	out := make([]entity.GraphEntityTypeSample, 0, limit)
	for _, n := range names[:limit] {
		out = append(out, entity.GraphEntityTypeSample{Name: n, EntityType: f.types[n]})
	}
	return out, truncated, nil
}

func (f *fakeGraphHealthStore) GraphEntityType(ctx context.Context, name string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f.typeFetches++
	if f.cancelAfterTypes > 0 && f.typeFetches >= f.cancelAfterTypes && f.cancelFunc != nil {
		f.cancelFunc()
	}
	return entity.NormalizeGraphEntityType(f.types[name]), nil
}

func TestGraphHealthService(t *testing.T) {
	newHealthStore := func() *fakeGraphHealthStore {
		return &fakeGraphHealthStore{
			fakeGraphAliasStore: &fakeGraphAliasStore{
				sources: map[string]string{
					"Apex英雄(Apex Legends)": testGameSrc("apex-legends", "a"),
					"Apex Legends":         testGameSrc("apex-legends", "a"),
					"义体":                   testGameSrc("cyberpunk-2077", "b"),
				},
			},
			types: map[string]string{
				"Apex英雄(Apex Legends)": "content",
				"Apex Legends":         "",
				"义体":                   "artifact",
			},
			snapshotLimit:     2,
			snapshotTruncated: true,
		}
	}

	t.Run("default snapshot reports exact totalEntities and honest typeTruncated=true with zero writes", func(t *testing.T) {
		st := newHealthStore()
		svc := NewGraphAliasService(st, GraphAliasOptions{})
		report, err := svc.Health(context.Background(), nil, false)
		if err != nil {
			t.Fatalf("Health err=%v", err)
		}
		if len(st.mergeCalls) != 0 {
			t.Fatalf("expected 0 writes, got %d", len(st.mergeCalls))
		}
		if report.TotalEntities != 3 || report.TypeSampledCount != 2 || !report.TypeTruncated || report.CrossLangMirrorAutoGroups != 1 {
			t.Fatalf("unexpected report: %+v", report)
		}
	})

	t.Run("full-type-scan reports typeTruncated=false and respects ctx cancel and >5000 cap", func(t *testing.T) {
		st := newHealthStore()
		svc := NewGraphAliasService(st, GraphAliasOptions{})
		report, err := svc.Health(context.Background(), nil, true)
		if err != nil {
			t.Fatalf("Health full scan err=%v", err)
		}
		if report.TotalEntities != 3 || report.TypeSampledCount != 3 || report.TypeTruncated || report.UnknownTypeCount != 1 {
			t.Fatalf("unexpected full scan report: %+v", report)
		}

		// Context cancel during full scan.
		ctx, cancel := context.WithCancel(context.Background())
		stCancel := newHealthStore()
		stCancel.cancelAfterTypes = 1
		stCancel.cancelFunc = cancel
		if _, err := NewGraphAliasService(stCancel, GraphAliasOptions{}).Health(ctx, nil, true); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}

		// >5000 entities capacity cap.
		big := make(map[string]string, MaxGraphAliasEntities+1)
		for i := 0; i <= MaxGraphAliasEntities; i++ {
			big[fmt.Sprintf("E%05d", i)] = testGameSrc("elden-ring", "a")
		}
		stBig := &fakeGraphHealthStore{fakeGraphAliasStore: &fakeGraphAliasStore{sources: big}}
		if _, err := NewGraphAliasService(stBig, GraphAliasOptions{}).Health(context.Background(), nil, false); !errors.Is(err, entity.ErrCapacity) {
			t.Fatalf(">5000 entities want ErrCapacity, got %v", err)
		}
	})
}
