package golden

import (
	"strings"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
)

func TestDefaultCasesValidityDistributionAndRuleCoverage(t *testing.T) {
	cases := DefaultCases()
	if len(cases) != 24 {
		t.Fatalf("expected 24 golden cases, got %d", len(cases))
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
	)
	kbModes := map[string]bool{}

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
		}
		for _, tag := range norm.Tags {
			if tag == "readonly" {
				sawReadOnly = true
			}
			if tag == "forum" {
				sawForum = true
			}
		}
	}

	if byType[entity.CaseTypeAssistantE2E] != 12 ||
		byType[entity.CaseTypeKBRecall] != 4 ||
		byType[entity.CaseTypeWebExtract] != 4 ||
		byType[entity.CaseTypePreferenceExtract] != 4 {
		t.Fatalf("unexpected case type distribution: %#v", byType)
	}
	if deepSearchCount != 2 {
		t.Fatalf("expected 2 deepSearch cases, got %d", deepSearchCount)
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
