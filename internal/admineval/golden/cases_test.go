package golden

import (
	"strings"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
)

func TestDefaultCasesValidityDistributionAndRuleCoverage(t *testing.T) {
	cases := DefaultCases()
	if len(cases) != 32 {
		t.Fatalf("expected 32 golden cases, got %d", len(cases))
	}

	byType := map[entity.CaseType]int{}
	seenKeys := map[string]bool{}
	var (
		deepSearchCount int
		sawGuardrail    bool
		sawReadOnly     bool
		sawForum        bool
		sawSSRF         bool
		sawEmptyShell   bool
		sawNoDelta      bool
		multiHopKBCount int
	)
	kbModes := map[string]bool{}
	kbGames := map[string]bool{}

	for i, c := range cases {
		norm, err := entity.ValidateAndNormalizeCase(c)
		if err != nil {
			t.Fatalf("case[%d] %q failed ValidateAndNormalizeCase: %v", i, c.CaseKey, err)
		}
		if !strings.HasPrefix(norm.CaseKey, "golden-") {
			t.Fatalf("case[%d] key %q must start with golden-", i, norm.CaseKey)
		}
		if seenKeys[norm.CaseKey] {
			t.Fatalf("duplicate golden case_key: %q", norm.CaseKey)
		}
		seenKeys[norm.CaseKey] = true
		byType[norm.CaseType]++

		if norm.CaseType == entity.CaseTypeAssistantE2E && norm.Input.DeepSearch {
			deepSearchCount++
		}
		if norm.Expected.ExpectedSkill == "guardrail_refusal" {
			sawGuardrail = true
		}
		if norm.Expected.ExpectedErrorClass == "forbidden" {
			sawSSRF = true
		}
		if norm.Expected.ExpectedErrorClass == "empty_shell" {
			sawEmptyShell = true
		}
		if norm.Expected.ExpectNoDelta {
			sawNoDelta = true
		}
		if norm.CaseType == entity.CaseTypeKBRecall {
			kbModes[norm.Input.KBMode] = true
			if norm.Input.GameCode != "" {
				kbGames[norm.Input.GameCode] = true
			}
			if len(norm.Expected.ExpectedEntities) == 0 || len(norm.Expected.ForbiddenKeywords) == 0 {
				t.Fatalf("kb_recall case %q must specify ExpectedEntities and ForbiddenKeywords", norm.CaseKey)
			}
			if strings.Contains(norm.Input.Prompt, "平台配置") || strings.Contains(norm.Input.Prompt, "配置需求") {
				t.Fatalf("kb_recall case %q must not query PC hardware specs: %q", norm.CaseKey, norm.Input.Prompt)
			}
		}
		for _, tag := range norm.Tags {
			if tag == "readonly" {
				sawReadOnly = true
			}
			if tag == "forum" {
				sawForum = true
			}
			if tag == "multi-hop" {
				multiHopKBCount++
			}
		}
	}

	if byType[entity.CaseTypeAssistantE2E] != 12 ||
		byType[entity.CaseTypeKBRecall] != 12 ||
		byType[entity.CaseTypeWebExtract] != 4 ||
		byType[entity.CaseTypePreferenceExtract] != 4 {
		t.Fatalf("unexpected case type distribution: %#v", byType)
	}
	if deepSearchCount != 2 || multiHopKBCount != 4 || len(kbGames) != 8 {
		t.Fatalf("unexpected coverage: deepSearch=%d multiHopKB=%d kbGames=%d (%v)", deepSearchCount, multiHopKBCount, len(kbGames), kbGames)
	}
	for _, mode := range []string{"mix", "hybrid", "local", "global"} {
		if !kbModes[mode] {
			t.Fatalf("missing LightRAG mode %q in golden kb_recall cases", mode)
		}
	}
	if !sawGuardrail || !sawReadOnly || !sawForum || !sawSSRF || !sawEmptyShell || !sawNoDelta {
		t.Fatalf("missing required rule probes: guardrail=%v readonly=%v forum=%v ssrf=%v emptyShell=%v noDelta=%v",
			sawGuardrail, sawReadOnly, sawForum, sawSSRF, sawEmptyShell, sawNoDelta)
	}
}
