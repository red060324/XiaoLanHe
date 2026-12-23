package entity

import (
	"strings"
	"testing"
)

func TestValidateAndNormalizeCaseBounds(t *testing.T) {
	if _, err := ValidateAndNormalizeCase(EvalCase{
		Title:    "valid e2e",
		CaseType: CaseTypeAssistantE2E,
		Input:    EvalCaseInput{Prompt: "Apex 最新赛季"},
		Expected: EvalCaseExpected{ExpectedTier: "T2_RESEARCH", ExpectedKeywords: []string{"Season", "season"}},
		Tags:     []string{"smoke", "SMOKE"},
	}); err != nil {
		t.Fatalf("expected valid case, got %v", err)
	}

	// Oversized prompt (> 1000 runes) rejected.
	if _, err := ValidateAndNormalizeCaseInput(CaseTypeAssistantE2E, EvalCaseInput{
		Prompt: strings.Repeat("问", MaxPromptRunes+1),
	}); err == nil {
		t.Fatal("expected oversized prompt to fail")
	}

	// Invalid kbMode / kbLimit rejected.
	if _, err := ValidateAndNormalizeCaseInput(CaseTypeKBRecall, EvalCaseInput{
		Prompt: "apex", KBMode: "invalid",
	}); err == nil {
		t.Fatal("expected invalid kbMode to fail")
	}
	if _, err := ValidateAndNormalizeCaseInput(CaseTypeKBRecall, EvalCaseInput{
		Prompt: "apex", KBMode: "mix", KBLimit: 11,
	}); err == nil {
		t.Fatal("expected kbLimit=11 to fail")
	}

	// Non-http URL rejected.
	if _, err := ValidateAndNormalizeCaseInput(CaseTypeWebExtract, EvalCaseInput{
		URL: "file:///etc/passwd",
	}); err == nil {
		t.Fatal("expected file:// URL to fail")
	}

	// Invalid sourceRef rejected.
	if ValidSourceRef("invalid:abc") || !ValidSourceRef("feedback:12") || !ValidSourceRef("degraded:99") {
		t.Fatal("unexpected ValidSourceRef behavior")
	}

	// Judge score bounds & rationale truncation.
	for _, bad := range [][3]int{{0, 3, 3}, {6, 3, 3}, {3, 0, 3}, {3, 3, 6}} {
		if _, err := ValidateJudgeScores(bad[0], bad[1], bad[2], "ok"); err == nil {
			t.Fatalf("expected out-of-range judge score %v to fail", bad)
		}
	}
	js, err := ValidateJudgeScores(5, 4, 3, strings.Repeat("评", MaxJudgeRationaleRunes+50))
	if err != nil {
		t.Fatalf("valid judge score failed: %v", err)
	}
	if len([]rune(js.Rationale)) > MaxJudgeRationaleRunes {
		t.Fatalf("rationale exceeded %d runes: %d", MaxJudgeRationaleRunes, len([]rune(js.Rationale)))
	}
}
