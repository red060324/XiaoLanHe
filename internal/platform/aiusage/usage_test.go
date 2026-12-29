package aiusage

import (
	"math"
	"testing"
)

func TestPricingBoundaries(t *testing.T) {
	for _, tc := range []struct {
		url, model string
		ok         bool
	}{
		{"https://dashscope.aliyuncs.com/compatible-mode/v1", "qwen3.8-flash", true},
		{"https://dashscope.aliyuncs.com/compatible-mode/v1/", "qwen3.8-flash", true},
		{"https://dashscope.aliyuncs.com/compatible-mode/v1", "qwen3.8-flash-other", false},
		{"https://dashscope.aliyuncs.com/compatible-mode/v1?other", "qwen3.8-flash", false},
		{"http://localhost/v1", "qwen3.8-flash", false},
	} {
		rates := Pricing(tc.url, tc.model, "")
		if rates[Answer] != tc.ok || rates[Structured] != tc.ok {
			t.Errorf("wrong applicability %v", tc)
		}
	}
	x, ok := Validate(1000, 100, 1100, 200, 40)
	if !ok {
		t.Fatal("valid sample rejected")
	}
	var est Estimate
	est.Add(x)
	if est.Nano != 930000 || est.Samples != 1 {
		t.Fatal(est)
	}
	est.Add(x)
	if est.Nano != 1860000 || est.Tokens.Input != 2000 {
		t.Fatal(est)
	}
	cached, ok := Validate(100, 0, 100, 100, 0)
	if !ok {
		t.Fatal("all cached input")
	}
	est.Add(cached)
	if est.Nano != 1870000 {
		t.Fatal(est)
	}
	for _, bad := range [][5]int{{}, {1, 0, 0, 0, 0}, {-1, 2, 1, 0, 0}, {1, 1, 2, 2, 0}, {1, 1, 2, 0, 2}, {10, 1, 11, -1, 0}, {100000001, 0, 100000001, 0, 0}} {
		if _, ok := Validate(bad[0], bad[1], bad[2], bad[3], bad[4]); ok {
			t.Fatal(bad)
		}
	}
	est.Nano = math.MaxUint64 - 1
	est.Add(x)
	if !est.Overflow {
		t.Fatal("silent money overflow")
	}
}

func TestMixedUsageOnlyPricesKnownSuccessfulCalls(t *testing.T) {
	for _, cached := range []int{0, 500} {
		var r Summary
		for i, n := range []int{cached, 500 - cached, 100} {
			u, ok := Validate(1000, 100, 1100, n, 0)
			r.Begin()
			r.Finish(Call{Tokens: u, Valid: ok, Success: i != 1, Priced: i != 2})
		}
		r.Begin()
		r.Finish(Call{Success: true, Priced: true})
		if r.Attempts != 4 || r.Finished != 4 || r.Failed != 1 || r.Valid != 3 || r.MissingPrice != 1 || r.MissingUsage != 1 || r.Priced.Samples != 1 || r.Tokens.Cached != 600 || r.Priced.Tokens.Cached != uint64(cached) || r.Priced.Nano != uint64(1070000-700*cached) {
			t.Fatalf("mixed: %+v", r)
		}
	}
}
