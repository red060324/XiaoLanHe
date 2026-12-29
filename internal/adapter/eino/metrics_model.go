package einoadapter

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

// ObservedChatModel keeps Eino types at the adapter boundary while collecting
// only request latency, bounded outcomes and provider-reported token counts. It
// never reads or records prompt or response content.
type ObservedChatModel struct {
	base     model.ToolCallingChatModel
	registry *platformmetrics.Registry
	role     aiusage.Role
}

func ObserveChatModel(base model.ToolCallingChatModel, registry *platformmetrics.Registry) *ObservedChatModel {
	return ObserveModelRole(base, registry, aiusage.Answer)
}

func ObserveModelRole(base model.ToolCallingChatModel, registry *platformmetrics.Registry, role aiusage.Role) *ObservedChatModel {
	if role >= aiusage.RoleCount {
		panic("invalid model role")
	}
	if registry == nil {
		registry = platformmetrics.Default()
	}
	return &ObservedChatModel{base: base, registry: registry, role: role}
}

func (m *ObservedChatModel) Generate(ctx context.Context, input []*schema.Message, options ...model.Option) (*schema.Message, error) {
	measurement := m.begin(ctx, "generate")
	response, err := m.base.Generate(ctx, input, options...)
	measurement.capture(response)
	measurement.finish(ctx, err)
	return response, err
}

func (m *ObservedChatModel) Stream(ctx context.Context, input []*schema.Message, options ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	measurement := m.begin(ctx, "stream")
	upstream, err := m.base.Stream(ctx, input, options...)
	if err != nil {
		measurement.finish(ctx, err)
		return nil, err
	}
	downstream, writer := schema.Pipe[*schema.Message](1)
	go func() {
		defer writer.Close()
		defer upstream.Close()
		// Record exactly once, before closing the downstream pipe. Its EOF
		// alone cannot establish how the provider stream actually terminated.
		var finalErr error
		defer func() { measurement.finish(ctx, finalErr) }()
		for {
			message, receiveErr := upstream.Recv()
			measurement.capture(message)
			if receiveErr != nil {
				if !errors.Is(receiveErr, io.EOF) {
					finalErr = receiveErr
				}
				return
			}
			if writer.Send(message, nil) {
				finalErr = context.Canceled
				return
			}
		}
	}()
	return downstream, nil
}

func (m *ObservedChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	bound, err := m.base.WithTools(tools)
	if err != nil {
		return nil, err
	}
	return &ObservedChatModel{base: bound, registry: m.registry, role: m.role}, nil
}

// measurement retains only the last cumulative numeric frame.
type measurement struct {
	collector   *aiusage.Collector
	registry    *platformmetrics.Registry
	started     time.Time
	source      aiusage.Source
	role        aiusage.Role
	observation platformmetrics.ModelObservation
	call        aiusage.Call
}

func (m *ObservedChatModel) begin(ctx context.Context, operation string) *measurement {
	a := &measurement{role: m.role, source: telemetry.AISource(ctx), started: time.Now()}
	a.observation.Operation = operation
	a.collector = telemetry.ReplyCollector(ctx)
	a.collector.Begin(m.role, operation == "stream")
	if !telemetry.IsTelemetrySuppressed(ctx) {
		a.registry = m.registry
		a.call.Priced = m.registry.BeginModel(a.source, m.role)
	}
	return a
}
func (a *measurement) capture(response *schema.Message) {
	if response == nil || response.ResponseMeta == nil || response.ResponseMeta.Usage == nil {
		return
	}
	u := response.ResponseMeta.Usage
	c, r := u.PromptTokenDetails.CachedTokens, u.CompletionTokensDetails.ReasoningTokens
	a.call.Tokens, a.call.Valid = aiusage.Validate(u.PromptTokens, u.CompletionTokens, u.TotalTokens, c, r)
	v := &a.observation
	v.UsageReported = true
	v.PromptTokens = max(0, u.PromptTokens)
	v.CompletionTokens = max(0, u.CompletionTokens)
	v.TotalTokens = max(0, u.TotalTokens)
	v.CachedTokens = max(0, c)
	v.ReasoningTokens = max(0, r)
}
func (a *measurement) finish(ctx context.Context, err error) {
	// An upstream writer may close without sending an error on cancellation.
	if err == nil {
		err = ctx.Err()
	}
	a.call.Success = err == nil
	a.collector.Finish(a.role, a.observation.Operation == "stream", a.call)
	if a.registry == nil {
		return
	}
	a.observation.Duration = time.Since(a.started)
	a.observation.Outcome = dependencyOutcome(err)
	a.registry.FinishModel(a.source, a.role, a.call)
	a.registry.ObserveModel(a.observation)
}

func dependencyOutcome(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	default:
		return "error"
	}
}

var _ model.ToolCallingChatModel = (*ObservedChatModel)(nil)
