package entry

import (
	"context"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	q "github.com/red060324/XiaoLanHe/internal/aiquota/entity"
	quotahttp "github.com/red060324/XiaoLanHe/internal/aiquota/entry"
	quota "github.com/red060324/XiaoLanHe/internal/aiquota/usecase"
	knowledge "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

type quotaStore struct {
	calls int
	last  q.Bucket
}

func (s *quotaStore) Reserve(_ context.Context, b q.Bucket) (q.Result, error) {
	s.calls++
	s.last = b
	if s.calls == 1 {
		return q.Minute, nil
	}
	return q.Allowed, nil
}
func (*quotaStore) DeleteBefore(context.Context, time.Time) error { return nil }

func TestKnowledgeQuotaRefundsOnlyProvisionalCapacity(t *testing.T) {
	store := &quotaStore{}
	gate := quotahttp.New(quota.New(store, [32]byte{1}), nil, metrics.NewRegistry())
	provider := &countingSearchProvider{}
	router := server.Default()
	guard := newSearchAdmission(time.Hour, 1, 1, time.Now)
	newHTTPWithSearchAdmission(knowledge.NewService(provider), knowledgeAuthenticator{}, "", guard).WithQuota(gate).Register(router)
	get := func(qs string) *ut.ResponseRecorder {
		return ut.PerformRequest(router.Engine, "GET", "/api/knowledge/search?"+qs, nil, ut.Header{Key: "Cookie", Value: "xlh_session=user"})
	}
	if get("query=q&bypassCache=x").Code != 400 || store.calls != 0 {
		t.Fatal("invalid search charged")
	}
	rejected := get("query=q&bypassCache=true")
	if rejected.Code != 429 || store.last.Kind != q.Search || store.last.Limits.Day != 120 || provider.calls.Load() != 0 {
		t.Fatal("missing identity or early rejection")
	}
	if get("query=q").Code != 200 || provider.calls.Load() != 1 {
		t.Fatal("provisional capacity leaked")
	}
	last := get("query=q")
	if last.Code != 429 || store.calls != 2 || provider.calls.Load() != 1 || string(last.Header().Peek("Cache-Control")) != "no-store" {
		t.Fatal("legacy protection lost")
	}
}
