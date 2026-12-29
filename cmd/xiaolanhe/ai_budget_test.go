package main

import (
	"context"
	"fmt"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/red060324/XiaoLanHe/internal/aiquota/entity"
	quotahttp "github.com/red060324/XiaoLanHe/internal/aiquota/entry"
	quotapg "github.com/red060324/XiaoLanHe/internal/aiquota/repository/postgres"
	quota "github.com/red060324/XiaoLanHe/internal/aiquota/usecase"
	"github.com/red060324/XiaoLanHe/internal/config"
	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	"github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

type budgetStore struct{}

func (budgetStore) Reserve(context.Context, entity.Bucket) (entity.Result, error) {
	return entity.Allowed, nil
}
func (budgetStore) DeleteBefore(context.Context, time.Time) error { return nil }

func TestApplicationObservationBudget(t *testing.T) {
	ctx := context.Background()
	logs, traces := observationBuffers()
	// Use the application's buffers and their configured limits, not the
	// empty snapshots or the library default for logs.
	logLimit := int(reflect.ValueOf(logs).Elem().FieldByName("maxBytes").Int())
	traceLimit := int(reflect.ValueOf(traces).Elem().FieldByName("maxBytes").Int())
	if logLimit != 960<<10 || traceLimit != 3072<<10 {
		t.Fatalf("wrong configured limits %d/%d", logLimit, traceLimit)
	}
	q := quota.New(budgetStore{}, [32]byte{1})
	var peers [config.MaxAIQuotaTrustedProxies]netip.Addr
	r := metrics.NewRegistry()
	gate := quotahttp.New(q, peers[:], r)
	for i := range entity.MaxConcurrent {
		done, d := q.Acquire(ctx, entity.Chat, int64(i+1), netip.Addr{})
		if done == nil {
			t.Fatal(d)
		}
		defer done()
	}
	if _, d := q.Acquire(ctx, entity.Title, 99, netip.Addr{}); d.Result != entity.Capacity {
		t.Fatal(d)
	}
	large := strings.Repeat("字", 400)
	attrs := map[string]string{}
	for i := range telemetry.MaxLogAttrs {
		attrs[fmt.Sprintf("k%02d", i)] = large
	}
	for range 330 {
		logs.Push(telemetry.LogEntry{Level: "INFO", Message: large, Attrs: attrs})
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(telemetry.NewLocalRingSpanProcessor(traces)))
	defer tp.Shutdown(ctx)
	tr := tp.Tracer("test")
	spanValue := strings.Repeat("字", telemetry.DefaultTraceAttrRunes)
	for range 115 {
		root, sp := tr.Start(ctx, "GET /api/synthetic")
		for range 47 {
			_, child := tr.Start(root, spanValue)
			for _, key := range []string{"assistant.skill_id", "assistant.tier", "assistant.route", "assistant.response_mode", "lightrag.mode", "search.provider", "search.mode", "tool.name"} {
				child.SetAttributes(attribute.String(key, spanValue))
			}
			child.End()
		}
		sp.End()
		if _, _, _, dropped, _ := traces.Stats(); dropped > 0 {
			break
		}
	}
	_, capLogs, droppedLogs, lb := logs.Stats()
	_, _, _, droppedTraces, tb := traces.Stats()
	if capLogs != 300 || droppedLogs == 0 || droppedTraces == 0 || lb < logLimit*9/10 || lb > logLimit || tb < traceLimit*9/10 || tb > traceLimit {
		t.Fatalf("buffer fill %d/%d log drops %d trace drops %d", lb, tb, droppedLogs, droppedTraces)
	}
	// Include aligned aggregates, the full four-slot service, both trusted
	// peer arrays, and the gate/store/config values. No per-visitor map.
	usage := reflect.TypeFor[aiusage.Snapshot]().Size()
	service := reflect.TypeFor[quota.Service]().Size()
	proxyBytes := reflect.TypeOf(peers).Size() + uintptr(reflect.ValueOf(gate).Elem().FieldByName("trusted").Cap())*reflect.TypeFor[netip.Addr]().Size()
	fixed := usage + service + proxyBytes + reflect.TypeFor[quotahttp.Gate]().Size() + reflect.TypeFor[quotapg.Store]().Size() + reflect.TypeFor[config.AIQuotaConfig]().Size()
	collector := reflect.TypeFor[aiusage.Collector]().Size()
	t.Logf("log=%d/%d trace=%d/%d usage=%d quota=%d peers=%d fixed=%d total bound=%d collector=%d", lb, logLimit, tb, traceLimit, usage, service, proxyBytes, fixed, uintptr(logLimit+traceLimit)+fixed, collector)
	if fixed > 64<<10 || int(fixed)+logLimit+traceLimit > 4<<20 || collector > 512 {
		t.Fatal("AI observation or collector budget exceeded")
	}
}
