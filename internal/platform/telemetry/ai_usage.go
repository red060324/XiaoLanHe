package telemetry

import (
	"context"

	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
)

type aiSourceKey struct{}

// WithAISource is set by trusted entry points. Detached memory tasks have
// no source in their new context and are counted separately.
func WithAISource(ctx context.Context, source aiusage.Source) context.Context {
	return context.WithValue(ctx, aiSourceKey{}, source)
}
func AISource(ctx context.Context) aiusage.Source {
	source, _ := ctx.Value(aiSourceKey{}).(aiusage.Source)
	if source >= aiusage.SourceCount {
		return aiusage.Other
	}
	return source
}

type replyCollectorKey struct{}

func WithReplyCollector(ctx context.Context, c *aiusage.Collector) context.Context {
	return context.WithValue(ctx, replyCollectorKey{}, c)
}
func ReplyCollector(ctx context.Context) *aiusage.Collector {
	c, _ := ctx.Value(replyCollectorKey{}).(*aiusage.Collector)
	return c
}
