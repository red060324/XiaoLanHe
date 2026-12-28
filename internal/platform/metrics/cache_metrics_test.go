package metrics

import (
	"strings"
	"testing"
)

func TestCacheAndGuardrailStaticRefusalMetricsLowCardinalityAndSnapshot(t *testing.T) {
	reg := NewRegistry()
	reg.RecordCacheOperation("assistant_reply", "hit")
	reg.RecordCacheOperation("assistant_reply", "miss")
	reg.RecordCacheOperation("assistant_reply", "miss")
	reg.RecordCacheOperation("assistant_reply", "bypass")
	reg.RecordCacheOperation("assistant_reply", "error")
	reg.RecordCacheOperation("kb_search", "hit")
	reg.RecordCacheOperation("kb_search", "hit")
	reg.RecordCacheOperation("kb_search", "miss")
	reg.RecordCacheOperation("kb_search", "bypass")
	reg.RecordCacheOperation("kb_search", "error")
	// Arbitrary user-controlled values must clamp to "unknown".
	reg.RecordCacheOperation("user:secret-query", "session-12345")
	reg.RecordGuardrailStaticRefusal("cn_system_prompt_extraction")
	reg.RecordGuardrailStaticRefusal("en_jailbreak_mode")
	reg.RecordGuardrailStaticRefusal("raw-user-prompt-text")

	prom := string(reg.Prometheus())
	for _, forbidden := range []string{"user:secret-query", "session-12345", "raw-user-prompt-text"} {
		if strings.Contains(prom, forbidden) {
			t.Fatalf("prometheus output leaked unbounded label %q:\n%s", forbidden, prom)
		}
	}
	for _, expected := range []string{
		`xiaolanhe_cache_operations_total{layer="assistant_reply",outcome="hit"} 1`,
		`xiaolanhe_cache_operations_total{layer="assistant_reply",outcome="miss"} 2`,
		`xiaolanhe_cache_operations_total{layer="kb_search",outcome="hit"} 2`,
		`xiaolanhe_cache_operations_total{layer="unknown",outcome="unknown"} 1`,
		`xiaolanhe_assistant_guardrail_static_refusals_total{rule="cn_system_prompt_extraction"} 1`,
		`xiaolanhe_assistant_guardrail_static_refusals_total{rule="en_jailbreak_mode"} 1`,
		`xiaolanhe_assistant_guardrail_static_refusals_total{rule="unknown"} 1`,
	} {
		if !strings.Contains(prom, expected) {
			t.Fatalf("missing expected metric line %q in:\n%s", expected, prom)
		}
	}

	snap := reg.Snapshot()
	if snap.Assistant.ReplyCacheHit != 1 || snap.Assistant.ReplyCacheMiss != 2 || snap.Assistant.ReplyCacheBypass != 1 || snap.Assistant.ReplyCacheError != 1 {
		t.Fatalf("unexpected assistant reply cache snapshot: %+v", snap.Assistant)
	}
	if snap.Assistant.GuardrailStaticRefusals != 3 {
		t.Fatalf("expected GuardrailStaticRefusals=3, got %d", snap.Assistant.GuardrailStaticRefusals)
	}
	if snap.LightRAG.SearchCacheHit != 2 || snap.LightRAG.SearchCacheMiss != 1 || snap.LightRAG.SearchCacheBypass != 1 || snap.LightRAG.SearchCacheError != 1 {
		t.Fatalf("unexpected kb search cache snapshot: %+v", snap.LightRAG)
	}
}
