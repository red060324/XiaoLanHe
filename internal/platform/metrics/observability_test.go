package metrics

import (
	"strings"
	"testing"
	"time"
)

func TestAssistantTTFTStrictLabelsAndFallbackL3Counters(t *testing.T) {
	reg := NewRegistry()
	reg.ObserveAssistantTTFT("T1_CATALOG_FACT", 120*time.Millisecond)
	reg.ObserveAssistantTTFT("sensitive-user-prompt-should-not-leak", 200*time.Millisecond)
	reg.ObserveAssistantFallback("triage", "invalid_json")
	reg.ObserveAssistantFallback("retrieval", "partial_source")
	reg.ObserveAssistantFallback("unknown_stage", "secret_token_123")
	reg.ObserveL3Extraction("saved")
	reg.ObserveL3Extraction("skipped_opt_out")
	reg.ObserveL3Extraction("user-pii-should-be-bounded")

	rendered := string(reg.Prometheus())
	for _, want := range []string{
		`xiaolanhe_assistant_ttft_seconds_count{route="t1_catalog_fact"} 1`,
		`xiaolanhe_assistant_ttft_seconds_count{route="unknown"} 1`,
		`xiaolanhe_assistant_fallbacks_total{stage="triage",reason="invalid_json"} 1`,
		`xiaolanhe_assistant_fallbacks_total{stage="retrieval",reason="partial_source"} 1`,
		`xiaolanhe_assistant_fallbacks_total{stage="unknown",reason="unknown"} 1`,
		`xiaolanhe_assistant_l3_extractions_total{outcome="saved"} 1`,
		`xiaolanhe_assistant_l3_extractions_total{outcome="skipped_opt_out"} 1`,
		`xiaolanhe_assistant_l3_extractions_total{outcome="unknown"} 1`,
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("expected rendered metrics to contain %q\n%s", want, rendered)
		}
	}
	for _, forbidden := range []string{"sensitive-user-prompt", "secret_token_123", "user-pii"} {
		if strings.Contains(rendered, forbidden) {
			t.Fatalf("metrics output leaked unbounded label %q", forbidden)
		}
	}
}
