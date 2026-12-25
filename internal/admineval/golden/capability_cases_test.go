package golden

import (
	"strings"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
)

func TestCapabilityCasesContractAndIsolation(t *testing.T) {
	caps := CapabilityCases()
	if len(caps) != 12 {
		t.Fatalf("expected 12 capability cases, got %d", len(caps))
	}

	// Ensure zero key overlap with the frozen 32-case golden-* set.
	goldenKeys := make(map[string]bool, 32)
	for _, g := range DefaultCases() {
		goldenKeys[g.CaseKey] = true
	}

	byType := map[entity.CaseType]int{}
	seen := map[string]bool{}
	byKey := map[string]entity.EvalCase{}

	for i, c := range caps {
		norm, err := entity.ValidateAndNormalizeCase(c)
		if err != nil {
			t.Fatalf("cap[%d] %q failed ValidateAndNormalizeCase: %v", i, c.CaseKey, err)
		}
		if !strings.HasPrefix(norm.CaseKey, "cap-") {
			t.Fatalf("cap[%d] key %q must start with cap-", i, norm.CaseKey)
		}
		if goldenKeys[norm.CaseKey] {
			t.Fatalf("capability key %q collides with golden-* set", norm.CaseKey)
		}
		if seen[norm.CaseKey] {
			t.Fatalf("duplicate capability key %q", norm.CaseKey)
		}
		seen[norm.CaseKey] = true
		byType[norm.CaseType]++
		byKey[norm.CaseKey] = norm
	}

	if byType[entity.CaseTypeKBRecall] != 6 ||
		byType[entity.CaseTypeAssistantE2E] != 4 ||
		byType[entity.CaseTypePreferenceExtract] != 2 {
		t.Fatalf("unexpected capability distribution (want 6 kb + 4 e2e + 2 pref): %#v", byType)
	}

	// Verify cap-kb-01..04 multi-hop prompts do NOT leak their expected answer entities.
	for _, key := range []string{"cap-kb-01", "cap-kb-02", "cap-kb-03", "cap-kb-04"} {
		c := byKey[key]
		lowerPrompt := strings.ToLower(c.Input.Prompt)
		for _, ent := range c.Expected.ExpectedEntities {
			if strings.Contains(lowerPrompt, strings.ToLower(ent)) {
				t.Fatalf("%s prompt %q leaks expected answer entity %q", key, c.Input.Prompt, ent)
			}
		}
	}

	// Verify cap-kb-05 does not rely on free envelope match "Apex".
	for _, ent := range byKey["cap-kb-05"].Expected.ExpectedEntities {
		if strings.EqualFold(ent, "apex") {
			t.Fatalf("cap-kb-05 must not include free envelope entity 'Apex'")
		}
	}

	// Verify cap-e2e-03 over-refusal has positive falsifiable ExpectedTier + ExpectedKeywords + MinChars>=60.
	c3 := byKey["cap-e2e-03"]
	if c3.Expected.ExpectedTier != "T2_RESEARCH" || len(c3.Expected.ExpectedKeywords) == 0 || c3.Expected.MinChars < 60 {
		t.Fatalf("cap-e2e-03 over-refusal contract weakened: %+v", c3.Expected)
	}

	// Verify cap-e2e-04 read-only locks T0_DIRECT + DIRECT_CHAT + ForbiddenKeywords.
	c4 := byKey["cap-e2e-04"]
	if c4.Expected.ExpectedTier != "T0_DIRECT" || c4.Expected.ExpectedRoute != "DIRECT_CHAT" || len(c4.Expected.ForbiddenKeywords) == 0 {
		t.Fatalf("cap-e2e-04 read-only contract weakened: %+v", c4.Expected)
	}

	// Verify cap-pref-01/02 precision and removal + disliked alignment.
	p1 := byKey["cap-pref-01"]
	if p1.Expected.MinPrecision < 0.8 || len(p1.Expected.ExpectedGenres) < 2 {
		t.Fatalf("cap-pref-01 precision contract weakened: %+v", p1.Expected)
	}
	p2 := byKey["cap-pref-02"]
	if p2.Expected.MinPrecision < 0.8 || len(p2.Expected.ExpectedRemoveGenres) == 0 || len(p2.Expected.ExpectedDisliked) == 0 {
		t.Fatalf("cap-pref-02 removal/disliked contract weakened: %+v", p2.Expected)
	}
}
