package eval

import (
	"context"
	"testing"
)

func TestDefaultReplaySuiteExecutesAll60Cases(t *testing.T) {
	cases := DefaultReplayCases()
	if len(cases) != 60 {
		t.Fatalf("expected 60 replay cases, got %d", len(cases))
	}
	report, err := RunReplaySuite(context.Background(), cases)
	if err != nil {
		t.Fatalf("run replay suite: %v", err)
	}
	if !report.Passed || report.PassedCases != 60 {
		t.Fatalf("replay suite failed (%d/%d): %v", report.PassedCases, report.TotalCases, report.Failures)
	}
}
