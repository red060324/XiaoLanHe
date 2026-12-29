package entry

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/red060324/XiaoLanHe/internal/aiquota/entity"
	quotahttp "github.com/red060324/XiaoLanHe/internal/aiquota/entry"
	quota "github.com/red060324/XiaoLanHe/internal/aiquota/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
	"github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/usecase"
)

type quotaStub struct {
	buckets []entity.Bucket
	result  entity.Result
}

func (s *quotaStub) Reserve(_ context.Context, b entity.Bucket) (entity.Result, error) {
	s.buckets = append(s.buckets, b)
	if s.result == entity.Uncertain {
		return s.result, errors.New("secret failure")
	}
	return s.result, nil
}
func (*quotaStub) DeleteBefore(context.Context, time.Time) error { return nil }

type quotaAuth struct{ httpAuthenticator }

func (a quotaAuth) Authenticate(ctx context.Context, tok string) (auth.Principal, error) {
	if tok == "unavailable" {
		return auth.Principal{}, errors.New("authentication failed")
	}
	return a.httpAuthenticator.Authenticate(ctx, tok)
}

func TestQuotaRejectionBeforeSideEffects(t *testing.T) {
	st, conv := &quotaStub{result: entity.Day}, &httpStore{}
	reg := metrics.NewRegistry()
	gate := quotahttp.New(quota.New(st, [32]byte{1}), nil, reg)
	server := NewHTTPWithQuota(":0", usecase.NewChat(conv, httpAssistant{}), usecase.NewWebSearch(httpSearchClient{}), quotaAuth{}, gate)
	send := func(path, body, cookie string) *ut.ResponseRecorder {
		method := "GET"
		var payload *ut.Body
		if body != "" {
			method = "POST"
			payload = &ut.Body{Body: strings.NewReader(body), Len: len(body)}
		}
		return ut.PerformRequest(server.server.Engine, method, path, payload,
			ut.Header{Key: "Cookie", Value: "xlh_session=" + cookie},
			ut.Header{Key: "X-Request-ID", Value: "quota-test"})
	}
	const msg = `{"message":"hi","bypassCache":true,"deepSearch":true}`
	for _, tc := range []struct{ path, body string }{
		{"/api/chat/message", `{"message":"x","sessionId":"bogus"}`},
		{"/api/chat/stream", `{"message":""}`},
		{"/api/chat/title", "{}"},
		{"/api/search/web?query=" + strings.Repeat("a", 101), ""},
	} {
		r := send(tc.path, tc.body, "admin")
		if r.Code != 400 {
			t.Fatalf("%s %d", tc.path, r.Code)
		}
	}
	if send("/api/search/web?query=hi", "", "unavailable").Code != 503 || len(st.buckets) != 0 {
		t.Fatal("unexpected reservation")
	}
	for _, tc := range []struct {
		path, body string
		group      entity.Kind
	}{
		{"/api/chat/message", msg, entity.Chat},
		{"/api/chat/stream", `{"message":"hi"}`, entity.Chat},
		{"/api/chat/title", `{"message":"hi"}`, entity.Title},
		{"/api/search/web?query=help", "", entity.Search},
	} {
		r := send(tc.path, tc.body, "admin")
		var e httpx.ErrorBody
		if r.Code != 429 || json.Unmarshal(r.Body.Bytes(), &e) != nil || e.Error.RequestID != "quota-test" || e.Error.Code != "ai_rate_limited" || e.Error.Fields["reason"] != "day" ||
			string(r.Header().Peek("Cache-Control")) != "no-store" || len(r.Header().Peek("Retry-After")) == 0 || len(r.Header().Peek("X-Conversation-ID")) != 0 || strings.Contains(string(r.Header().Peek("Content-Type")), "event-stream") {
			t.Fatalf("%s %d %s", tc.path, r.Code, r.Body.String())
		}
		b := st.buckets[len(st.buckets)-1]
		if b.Kind != tc.group || b.Limits.Day != 120 {
			t.Fatalf("wrong quota %v", b.Kind)
		}
	}
	if st.buckets[0].Digest != st.buckets[1].Digest || st.buckets[0].Digest == st.buckets[2].Digest {
		t.Fatal("quota grouping")
	}
	st.result = entity.Uncertain
	r := send("/api/chat/stream", msg, "expired")
	if r.Code != 503 || !strings.Contains(r.Body.String(), "ai_quota_unavailable") || strings.Contains(r.Body.String(), "secret") || string(r.Header().Peek("Retry-After")) != "1" || st.buckets[4].Limits.Day != 30 {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
	if len(conv.roles) != 0 || len(conv.sessionKeys) != 0 {
		t.Fatal("conversation written")
	}
	st.result = entity.Allowed
	if r := send("/api/chat/message", `{"message":"hi"}`, ""); r.Code != 200 || len(conv.roles) != 2 {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
}
