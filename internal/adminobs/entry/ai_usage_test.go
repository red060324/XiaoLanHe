package entry

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"

	runtime "github.com/red060324/XiaoLanHe/internal/adminobs/repository/runtime"
	adminobs "github.com/red060324/XiaoLanHe/internal/adminobs/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	"github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

func TestUsageOverviewPermissionsAndAmounts(t *testing.T) {
	h := server.New()
	reg := metrics.NewRegistry()
	reg.ConfigureAIPricing("https://dashscope.aliyuncs.com/compatible-mode/v1", aiusage.Model, "unsupported")
	reg.EnableAdmission()
	reg.RecordAdmission("chat", "allowed")
	reg.RecordAdmission("chat", "day")
	svc := adminobs.NewService(runtime.NewMetricsAdapter(reg), nil, stubLogs{}, stubTraces{}, nil, adminobs.Config{})
	NewHTTP(svc, stubAuth{principals: map[string]auth.Principal{"user": {UserID: 1, Role: auth.RoleUser}, "admin": {UserID: 2, Role: auth.RoleAdmin}}}).Register(h)
	get := func(token string, want int) string {
		t.Helper()
		r := ut.PerformRequest(h.Engine, "GET", "/api/admin/observability/overview", nil, ut.Header{Key: "Cookie", Value: "xlh_session=" + token})
		if r.Code != want || string(r.Header().Peek("Cache-Control")) != "no-store" {
			t.Fatalf("response %d %s", r.Code, r.Body.String())
		}
		return r.Body.String()
	}
	for _, p := range []string{get("", 401), get("user", 403)} {
		if strings.Contains(p, "aiUsage") {
			t.Fatal("usage disclosed")
		}
	}
	if body := get("admin", 200); !strings.Contains(body, `"costNanoCny":null`) || !strings.Contains(body, `"savedNanoCny":null`) {
		t.Fatal("missing estimates reported as zero")
	}
	orig := &aiusage.Collector{}
	for i, role := range []aiusage.Role{aiusage.Answer, aiusage.Answer, aiusage.Structured} {
		call := aiusage.Call{Success: i != 1, Valid: true, Tokens: aiusage.Tokens{Input: 1000, Output: 100, Cached: uint64(200 * i)}, Priced: reg.BeginModel(aiusage.Chat, role)}
		reg.FinishModel(aiusage.Chat, role, call)
		if i == 0 {
			orig.Begin(role, false)
			orig.Finish(role, false, call)
		}
	}
	u, _ := orig.ForCache()
	reg.RecordReplyHit(u)
	reg.RecordReplyHit(nil)
	reg.RecordCacheOperation("kb_search", "hit")
	r := get("admin", 200)
	var body struct {
		AIUsage struct {
			Total struct {
				Attempts, Finished, Failed, EstimatedCalls, MissingPrice int
				CostNanoCny                                              string
				Tokens, PricedTokens                                     struct{ Input, Cached, Output string }
			}
			ReplySavings struct {
				Hits, EstimatedHits, UnknownHits int
				SavedNanoCny                     string
			}
			PriceBasis struct {
				InputNanoCny, CachedNanoCny, OutputNanoCny int
				AnswerSupported, StructuredSupported       bool
			}
			Admission struct {
				Enabled bool
				Chat    struct{ Allowed, Day int }
			}
		}
	}
	if err := json.Unmarshal([]byte(r), &body); err != nil {
		t.Fatal(err)
	}
	got := body.AIUsage
	sum, saved, basis := got.Total, got.ReplySavings, got.PriceBasis
	if sum.Attempts != 3 || sum.Finished != 3 || sum.Failed != 1 || sum.MissingPrice != 1 || sum.EstimatedCalls != 1 || sum.CostNanoCny != "1070000" || sum.Tokens.Input != "3000" || sum.Tokens.Cached != "600" || sum.PricedTokens.Cached != "0" || sum.PricedTokens.Output != "100" || sum.PricedTokens.Input != "1000" || saved.Hits != 2 || saved.EstimatedHits != 1 || saved.UnknownHits != 1 || saved.SavedNanoCny != "1070000" || !got.Admission.Enabled || got.Admission.Chat.Allowed != 1 || got.Admission.Chat.Day != 1 || basis.InputNanoCny != 800 || basis.CachedNanoCny != 100 || basis.OutputNanoCny != 2700 || !basis.AnswerSupported || basis.StructuredSupported {
		t.Fatalf("usage summary %+v", got)
	}
	if strings.Contains(r, "unsupported") || strings.Contains(r, "dashscope.aliyuncs.com") {
		t.Fatal("provider configuration disclosed")
	}
}
