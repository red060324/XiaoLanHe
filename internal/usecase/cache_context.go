package usecase

import "context"

type cacheBypassContextKey struct{}

// WithCacheBypass marks ctx so downstream read-only knowledge retrievers skip
// cache reads, cache writes, and shared singleflight coalescing.
func WithCacheBypass(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, cacheBypassContextKey{}, true)
}

// IsCacheBypassed reports whether ctx requests bypassing downstream caches.
func IsCacheBypassed(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(cacheBypassContextKey{}).(bool)
	return v
}
