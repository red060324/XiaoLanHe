package metrics

import (
	"math"
	"sync"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
)

func TestReplyCoverageSnapshotIsAtomic(t *testing.T) {
	r := NewRegistry()
	r.ConfigureAIPricing("https://dashscope.aliyuncs.com/compatible-mode/v1", aiusage.Model, "")
	collector := new(aiusage.Collector)
	collector.Begin(aiusage.Answer, false)
	collector.Finish(aiusage.Answer, false, aiusage.Call{Tokens: aiusage.Tokens{Input: 1000, Cached: 200, Output: 100}, Valid: true, Success: true, Priced: true})
	o, ok := collector.ForCache()
	if !ok || o == nil {
		t.Fatal("no original")
	}
	record := func() {
		r.RecordReplyHit(o)
		r.RecordCacheOperation("assistant_reply", "hit")
	}
	record()
	for name, n := range map[string]int{"miss": 3, "bypass": 7, "error": 4} {
		for range n {
			r.RecordCacheOperation("assistant_reply", name)
		}
	}
	for range 3 {
		r.RecordCacheOperation("kb_search", "hit")
	}
	r.RecordCacheOperation("kb_search", "miss")
	check := func() MetricsSnapshot {
		snap := r.Snapshot()
		u := snap.AIUsage
		if u.ReplySavings.Samples+u.UnpricedHits != snap.Assistant.ReplyCacheHit || u.Total.Attempts != 0 {
			t.Fatalf("inconsistent hits %d priced %d unknown %d", snap.Assistant.ReplyCacheHit, u.ReplySavings.Samples, u.UnpricedHits)
		}
		return snap
	}
	snap := check()
	a, k := snap.Assistant, snap.LightRAG
	if a.ReplyCacheHit != 2 || a.ReplyCacheMiss != 3 || a.ReplyCacheBypass != 7 || a.ReplyCacheError != 4 ||
		k.SearchCacheHit != 3 || k.SearchCacheMiss != 1 || snap.AIUsage.ReplySavings.Nano != 930000 || snap.AIUsage.UnpricedHits != 1 {
		t.Fatal("wrong cache breakdown")
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 1000 {
				record()
			}
		}()
	}
	for range 50 {
		check()
	}
	wg.Wait()
	if check().Assistant.ReplyCacheHit != 8002 {
		t.Fatal("lost or double-counted hit")
	}
	// Rollover of the amount must not lose any hit or expose a partial cost.
	r.usage.ReplySavings.Nano = math.MaxUint64
	record()
	record()
	if !check().AIUsage.ReplySavings.Overflow {
		t.Fatal("lost overflow marker")
	}
}
