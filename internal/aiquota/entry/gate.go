// Package entry translates validated, public HTTP requests to an admission
// decision. Internal tool calls never traverse this gate.
package entry

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/red060324/XiaoLanHe/internal/aiquota/entity"
	"github.com/red060324/XiaoLanHe/internal/aiquota/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/httpauth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
	"github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

type Gate struct {
	service  *usecase.Service
	trusted  []netip.Addr
	registry *metrics.Registry
}

func New(service *usecase.Service, trusted []netip.Addr, registry *metrics.Registry) *Gate {
	if service == nil || registry == nil {
		panic("missing AI quota service or registry")
	}
	registry.EnableAdmission()
	return &Gate{service: service, trusted: slices.Clone(trusted), registry: registry}
}

// PublicSearch preserves the original public search routes when disabled.
func (g *Gate) PublicSearch(auth httpauth.Authenticator, h app.HandlerFunc) []app.HandlerFunc {
	if g == nil {
		return []app.HandlerFunc{h}
	}
	if auth == nil {
		panic("AI quota requires an authenticator")
	}
	return []app.HandlerFunc{httpauth.Optional(auth), h}
}

func clientAddress(remote net.Addr, forwarded [][]byte, trusted []netip.Addr) netip.Addr {
	tcp, ok := remote.(*net.TCPAddr)
	if !ok || tcp == nil || tcp.Zone != "" {
		return netip.Addr{}
	}
	peer := tcp.AddrPort().Addr().Unmap()
	if !peer.IsValid() || peer.IsUnspecified() {
		return netip.Addr{}
	}
	if len(forwarded) != 1 || !slices.Contains(trusted, peer) {
		return peer
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(string(forwarded[0])))
	if err != nil || addr.Zone() != "" || addr.Unmap().IsUnspecified() {
		return peer
	}
	return addr.Unmap()
}

// Enter must run after validation but before preparing a session or starting
// the response. On a non-nil release, defer it for the entire handler.
func (g *Gate) Enter(ctx context.Context, c *app.RequestContext, k entity.Kind) func() {
	if g == nil {
		return func() {}
	}
	p, _ := httpauth.Principal(c)
	var ip netip.Addr
	if p.UserID <= 0 {
		ip = clientAddress(c.RemoteAddr(), c.Request.Header.PeekAll("X-Forwarded-For"), g.trusted)
	}
	release, d := g.service.Acquire(ctx, k, p.UserID, ip)
	if release != nil {
		g.registry.RecordAdmission(k.String(), "allowed")
		return release
	}
	c.Header("Cache-Control", "no-store")
	if ctx.Err() != nil {
		if !httpx.WriteDeadlineError(c, ctx.Err()) {
			httpx.WriteError(c, consts.StatusRequestTimeout, "request_cancelled", "request was cancelled", nil)
		}
		return nil
	}
	g.registry.RecordAdmission(k.String(), string(d.Result))
	c.Header("Retry-After", strconv.Itoa(d.RetryAfter))
	if d.Result == entity.Unavailable {
		httpx.WriteError(c, consts.StatusServiceUnavailable, "ai_quota_unavailable", "AI quota is temporarily unavailable", nil)
	} else {
		httpx.WriteError(c, consts.StatusTooManyRequests, "ai_rate_limited", "AI request limit reached", map[string]string{"reason": string(d.Result)})
	}
	return nil
}
