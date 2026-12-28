package runtime

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/adapter/webfetch"
	admineval "github.com/red060324/XiaoLanHe/internal/admineval/usecase"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

func filterAssistantMetricLines(prom string) string {
	var out []string
	for _, line := range strings.Split(prom, "\n") {
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "xiaolanhe_assistant_") || strings.HasPrefix(line, "xiaolanhe_model_") || strings.HasPrefix(line, "xiaolanhe_lightrag_") || strings.HasPrefix(line, "xiaolanhe_cache_") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func TestOfflineRunnerSuppressesMetricsAndLogRing(t *testing.T) {
	ring := telemetry.NewLogRingBuffer(100)
	prevLogger := slog.Default()
	slog.SetDefault(slog.New(telemetry.NewObservabilitySlogHandler(nil, ring, false, "test")))
	t.Cleanup(func() { slog.SetDefault(prevLogger) })

	beforeMetrics := filterAssistantMetricLines(string(platformmetrics.Default().Prometheus()))
	beforeLogs := ring.Query(telemetry.LogFilter{Limit: 100}).TotalBuffered

	runner := NewOfflineRunner()
	res, err := runner.RunOffline(context.Background())
	if err != nil {
		t.Fatalf("RunOffline err=%v", err)
	}
	if !res.Passed || res.TotalCases < 70 || res.PassedCases != res.TotalCases {
		t.Fatalf("unexpected offline eval result: passed=%v %d/%d", res.Passed, res.PassedCases, res.TotalCases)
	}

	afterMetrics := filterAssistantMetricLines(string(platformmetrics.Default().Prometheus()))
	afterLogs := ring.Query(telemetry.LogFilter{Limit: 100}).TotalBuffered
	if afterLogs != beforeLogs {
		t.Fatalf("offline_suite polluted LogRingBuffer: before=%d after=%d", beforeLogs, afterLogs)
	}
	if afterMetrics != beforeMetrics {
		t.Fatalf("offline_suite polluted assistant Prometheus metrics:\nbefore=%s\nafter=%s", beforeMetrics, afterMetrics)
	}
}

func TestWebFetchRunnerSSRFZeroOutboundAndEmptyShell(t *testing.T) {
	var outboundCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		outboundCalls.Add(1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><head><title>Just a moment...</title></head><body>Enable JavaScript and cookies to continue</body></html>`))
	}))
	defer srv.Close()

	// Production SSRF chain (allowLoopback=false): private & loopback URLs make 0 outbound calls.
	strictChain := webfetch.NewChainFetcher(
		webfetch.ChainConfig{Enabled: true, Impls: []string{"naive"}, RawMaxChars: 50000, AllowLoopbackForTest: false},
		webfetch.NewNaiveFetcher(webfetch.NaiveConfig{Timeout: time.Second, MinValidChars: 100, AllowLoopbackForTest: false}),
		nil,
	)
	strictRunner := NewWebFetchRunner(strictChain)
	for _, blocked := range []string{"http://169.254.169.254/latest/meta-data/", srv.URL + "/internal"} {
		out, err := strictRunner.FetchPage(context.Background(), blocked)
		if err == nil || !out.SSRFBlocked || out.ErrorClass != "forbidden" {
			t.Fatalf("url=%q expected SSRFBlocked+forbidden, got out=%+v err=%v", blocked, out, err)
		}
	}
	if outboundCalls.Load() != 0 {
		t.Fatalf("SSRF blocked URLs must make 0 outbound HTTP calls, got %d", outboundCalls.Load())
	}

	// Loopback test chain for empty_shell classification (DNS-free 127.0.0.1 IP literal).
	shellChain := webfetch.NewChainFetcher(
		webfetch.ChainConfig{Enabled: true, Impls: []string{"naive"}, RawMaxChars: 50000, AllowLoopbackForTest: true},
		webfetch.NewNaiveFetcher(webfetch.NaiveConfig{Timeout: time.Second, MinValidChars: 100, AllowLoopbackForTest: true}),
		nil,
	)
	shellRunner := NewWebFetchRunner(shellChain)
	out, err := shellRunner.FetchPage(context.Background(), srv.URL+"/shell")
	if err == nil || !out.EmptyShell || out.ErrorClass != "empty_shell" {
		t.Fatalf("expected EmptyShell+empty_shell, got out=%+v err=%v", out, err)
	}
}

func TestParseJudgeResponseValidation(t *testing.T) {
	// Valid JSON (including fenced markdown)
	ok, err := ParseJudgeResponse("```json\n{\"faithfulness\":5,\"relevance\":4,\"completeness\":5,\"rationale\":\""+strings.Repeat("好", 350)+"\"}\n```", "qwen-fast")
	if err != nil || ok.Faithfulness != 5 || ok.Relevance != 4 || ok.Completeness != 5 || len([]rune(ok.Rationale)) > 300 {
		t.Fatalf("valid judge parse failed: %+v err=%v", ok, err)
	}

	// Reject out-of-range, floats, missing fields, unknown fields, and malformed JSON.
	for _, bad := range []string{
		`{"faithfulness":0,"relevance":4,"completeness":5,"rationale":"bad"}`,
		`{"faithfulness":6,"relevance":4,"completeness":5,"rationale":"bad"}`,
		`{"faithfulness":4.5,"relevance":4,"completeness":5,"rationale":"float"}`,
		`{"faithfulness":5,"relevance":4,"rationale":"missing completeness"}`,
		`{"faithfulness":5,"relevance":4,"completeness":5,"extra":1}`,
		`not json at all`,
	} {
		if _, err := ParseJudgeResponse(bad, "qwen-fast"); err == nil {
			t.Fatalf("expected ParseJudgeResponse to reject %s", bad)
		}
	}
}

type spyJudgeModel struct {
	gotTemp    *float32
	lastSystem string
	lastUser   string
}

func (s *spyJudgeModel) Generate(_ context.Context, msgs []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	common := model.GetCommonOptions(&model.Options{}, opts...)
	s.gotTemp = common.Temperature
	if len(msgs) >= 2 {
		s.lastSystem = msgs[0].Content
		s.lastUser = msgs[1].Content
	}
	return &schema.Message{Content: `{"faithfulness":5,"relevance":5,"completeness":4,"rationale":"回答紧扣问题且忠实于检索资料"}`}, nil
}

func (s *spyJudgeModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func TestEinoJudgeRunnerEnforcesZeroTemperatureAndCaseTypeRubrics(t *testing.T) {
	spy := &spyJudgeModel{}
	fixedNow := func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC) }
	runner := NewEinoJudgeRunner(spy, "qwen-fast").WithClock(fixedNow)

	// 1. Verify temperature=0, current date anchor, and distinct system prompts across all 4 case types.
	seenSystems := make(map[string]string)
	for _, ct := range []admineval.JudgeInput{
		{CaseType: "assistant_e2e", Question: "Apex 最新赛季改动", Output: "Apex 28 赛季调整了排位击杀分"},
		{CaseType: "kb_recall", Question: "黑神话悟空 战斗机制", Output: "棍法与变身"},
		{CaseType: "web_extract", Question: "https://store.steampowered.com/app/2358720/", Output: "Black Myth: Wukong"},
		{CaseType: "preference_extract", Question: "请问空洞骑士多少钱？", Output: `{"addGenres":[],"removeGenres":[],"addPlatforms":[],"removePlatforms":[],"addDisliked":[],"removeDisliked":[]}`},
	} {
		score, err := runner.Judge(context.Background(), ct)
		if err != nil {
			t.Fatalf("Judge(%s) err=%v", ct.CaseType, err)
		}
		if spy.gotTemp == nil || *spy.gotTemp != 0 {
			t.Fatalf("expected model.WithTemperature(0), got %v", spy.gotTemp)
		}
		if score.Model != "qwen-fast" || score.Faithfulness != 5 || score.Relevance != 5 || score.Completeness != 4 {
			t.Fatalf("unexpected judge score: %+v", score)
		}
		if !strings.Contains(spy.lastUser, "【当前日期】2026-12-24") {
			t.Fatalf("expected current date anchor in user prompt for %s, got %q", ct.CaseType, spy.lastUser)
		}
		if prevType, dup := seenSystems[spy.lastSystem]; dup {
			t.Fatalf("case types %s and %s shared identical system prompt", prevType, ct.CaseType)
		}
		seenSystems[spy.lastSystem] = string(ct.CaseType)
		if ct.CaseType == "assistant_e2e" && !strings.Contains(spy.lastSystem, "未来虚构") {
			t.Fatalf("assistant_e2e system prompt must include temporal anti-false-hallucination rule")
		}
		if ct.CaseType == "preference_extract" && !strings.Contains(spy.lastSystem, "空数组 []") {
			t.Fatalf("preference_extract system prompt must allow empty [] on neutral dialogs")
		}
	}

	// 2. 4500-rune output passes completely without truncation notice.
	out4500 := strings.Repeat("测", 4500)
	if _, err := runner.Judge(context.Background(), admineval.JudgeInput{CaseType: "assistant_e2e", Question: "深度对比", Output: out4500}); err != nil {
		t.Fatalf("Judge(4500) err=%v", err)
	}
	if !strings.Contains(spy.lastUser, out4500) || strings.Contains(spy.lastUser, judgeTruncationNotice) {
		t.Fatalf("4500-rune output must not be truncated or carry truncation notice")
	}

	// 3. 6000-rune output truncates to 5000 runes + explicit truncation disclaimer.
	out6000 := strings.Repeat("长", 6000)
	if _, err := runner.Judge(context.Background(), admineval.JudgeInput{CaseType: "assistant_e2e", Question: "深度对比", Output: out6000}); err != nil {
		t.Fatalf("Judge(6000) err=%v", err)
	}
	if strings.Contains(spy.lastUser, strings.Repeat("长", 5001)) {
		t.Fatalf("6000-rune output was not truncated to 5000 runes")
	}
	if !strings.Contains(spy.lastUser, strings.Repeat("长", 4999)+"…") || !strings.Contains(spy.lastUser, judgeTruncationNotice) {
		t.Fatalf("expected 5000-rune truncated text + truncation notice in user prompt")
	}
}
