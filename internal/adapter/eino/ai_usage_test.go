package einoadapter

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	pm "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

type usageStreamStub struct {
	observedModelFake
	openErr  bool
	finalErr bool
}

func (s *usageStreamStub) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if s.openErr {
		return nil, errors.New("upstream unavailable")
	}
	r, w := schema.Pipe[*schema.Message](3)
	w.Send(messageWithUsage(2, 1), nil)
	w.Send(messageWithUsage(1000, 100), nil)
	if s.finalErr {
		w.Send(nil, errors.New("provider read error"))
	}
	w.Close()
	return r, nil
}

func TestUsageAttributionAndTerminalFrames(t *testing.T) {
	registry := pm.NewRegistry()
	registry.ConfigureAIPricing("https://dashscope.aliyuncs.com/compatible-mode/v1", "qwen3.8-flash", "qwen3.8-flash")
	upstream := &usageStreamStub{}
	upstream.generate = messageWithUsage(1000, 100)
	observed := ObserveModelRole(upstream, registry, aiusage.Answer)
	ctx := telemetry.WithAISource(context.Background(), aiusage.Chat)
	for i := 0; i < 3; i++ {
		upstream.openErr = i == 2
		upstream.finalErr = i == 1
		r, err := observed.Stream(ctx, nil)
		if upstream.openErr {
			if err == nil {
				t.Fatal("missing setup error")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		for {
			_, err = r.Recv()
			if err != nil {
				if !errors.Is(err, io.EOF) {
					t.Fatal(err)
				}
				break
			}
		}
		r.Close()
	}
	fast := ObserveModelRole(upstream, registry, aiusage.Structured)
	bound, err := fast.WithTools(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []aiusage.Source{aiusage.Title, aiusage.LiveEval, aiusage.Other} {
		if _, err := bound.Generate(telemetry.WithAISource(context.Background(), source), nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := bound.Generate(telemetry.WithSuppressTelemetry(ctx), nil); err != nil {
		t.Fatal(err)
	}
	s := registry.Snapshot().AIUsage
	chat := s.Sources[aiusage.Chat]
	if chat.Attempts != 3 || chat.Finished != 3 || chat.Failed != 2 || chat.Valid != 2 || chat.Tokens.Input != 2000 || chat.Priced.Nano != 1070000 || s.Total.Attempts != 6 || s.Total.Priced.Samples != 4 {
		t.Fatalf("usage %+v", s)
	}
	for _, src := range []aiusage.Source{aiusage.Title, aiusage.LiveEval, aiusage.Other} {
		if s.Sources[src].Priced.Nano != 1070000 || s.Roles[src][aiusage.Structured].Attempts != 1 {
			t.Fatalf("lost source/role %d", src)
		}
	}
}

type heldUsageStream struct {
	observedModelFake
	done chan struct{}
}

func (s *heldUsageStream) Stream(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	r, w := schema.Pipe[*schema.Message](1)
	w.Send(messageWithUsage(20, 5), nil)
	go func() {
		defer close(s.done)
		<-ctx.Done()
		// Some providers signal cancellation by closing the writer without a final error.
		w.Close()
	}()
	return r, nil
}

func TestCancelledProviderEOFIsNotEstimated(t *testing.T) {
	reg := pm.NewRegistry()
	reg.ConfigureAIPricing("https://dashscope.aliyuncs.com/compatible-mode/v1", aiusage.Model, "")
	upstream := &heldUsageStream{done: make(chan struct{})}
	m := ObserveModelRole(upstream, reg, aiusage.Answer)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &aiusage.Collector{}
	r, err := m.Stream(telemetry.WithReplyCollector(ctx, c), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err = r.Recv(); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.ForCache(); ok {
		t.Fatal("in-flight response eligible")
	}
	cancel()
	if _, err = r.Recv(); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	<-upstream.done
	s := reg.Snapshot().AIUsage.Total
	if o, write := c.ForCache(); write || o != nil || s.Attempts != 1 || s.Finished != 1 || s.Failed != 1 || s.Valid != 1 || s.Priced.Samples != 0 {
		t.Fatalf("cancelled provider counted as clean: %+v", s)
	}
}
