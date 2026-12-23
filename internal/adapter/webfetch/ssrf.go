package webfetch

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

type classifiedWebFetchError struct {
	msg   string
	class string
}

func (e *classifiedWebFetchError) Error() string               { return e.msg }
func (e *classifiedWebFetchError) TelemetryErrorClass() string { return e.class }

var (
	ErrBlockedURL          = errors.New("blocked non-public or unsafe URL")
	ErrFetchUnavailable    = errors.New("web page fetch unavailable")
	ErrInsufficientContent = error(&classifiedWebFetchError{
		msg:   "extracted web page content insufficient or JS shell",
		class: "empty_shell",
	})
)

type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

var (
	cgnatPrefix      = netip.MustParsePrefix("100.64.0.0/10")
	benchmarkPrefix  = netip.MustParsePrefix("198.18.0.0/15")
	thisNetPrefix    = netip.MustParsePrefix("0.0.0.0/8")
	docV6Prefix      = netip.MustParsePrefix("2001:db8::/32")
	maxRedirectCount = 3
)

func ValidatePublicURL(ctx context.Context, rawURL string, resolver Resolver, allowLoopbackForTest bool) (*url.URL, []net.IP, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || len(rawURL) > 2048 {
		platformmetrics.Default().RecordWebFetch("chain", "ssrf_blocked")
		return nil, nil, ErrBlockedURL
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed == nil {
		platformmetrics.Default().RecordWebFetch("chain", "ssrf_blocked")
		return nil, nil, ErrBlockedURL
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		platformmetrics.Default().RecordWebFetch("chain", "ssrf_blocked")
		return nil, nil, ErrBlockedURL
	}
	if parsed.User != nil {
		platformmetrics.Default().RecordWebFetch("chain", "ssrf_blocked")
		return nil, nil, ErrBlockedURL
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if host == "" {
		platformmetrics.Default().RecordWebFetch("chain", "ssrf_blocked")
		return nil, nil, ErrBlockedURL
	}
	if port := parsed.Port(); port != "" && !allowLoopbackForTest {
		if port != "80" && port != "443" {
			platformmetrics.Default().RecordWebFetch("chain", "ssrf_blocked")
			return nil, nil, ErrBlockedURL
		}
	}
	if !allowLoopbackForTest && isReservedHostname(host) {
		platformmetrics.Default().RecordWebFetch("chain", "ssrf_blocked")
		return nil, nil, ErrBlockedURL
	}

	if ip := net.ParseIP(host); ip != nil {
		if !isAllowedIP(ip, allowLoopbackForTest) {
			platformmetrics.Default().RecordWebFetch("chain", "ssrf_blocked")
			return nil, nil, ErrBlockedURL
		}
		return parsed, []net.IP{ip}, nil
	}

	if resolver == nil {
		resolver = net.DefaultResolver
	}
	dnsCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	addrs, err := resolver.LookupIPAddr(dnsCtx, host)
	if err != nil || len(addrs) == 0 {
		platformmetrics.Default().RecordWebFetch("chain", "ssrf_blocked")
		return nil, nil, ErrBlockedURL
	}

	ips := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		if !isAllowedIP(addr.IP, allowLoopbackForTest) {
			platformmetrics.Default().RecordWebFetch("chain", "ssrf_blocked")
			return nil, nil, ErrBlockedURL
		}
		ips = append(ips, addr.IP)
	}
	return parsed, ips, nil
}

func isReservedHostname(host string) bool {
	if host == "localhost" || host == "host.docker.internal" || host == "metadata.google.internal" {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".home.arpa"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func isAllowedIP(ip net.IP, allowLoopbackForTest bool) bool {
	if len(ip) == 0 {
		return false
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if allowLoopbackForTest && addr.IsLoopback() {
		return true
	}
	if addr.IsUnspecified() || addr.IsLoopback() || addr.IsPrivate() || addr.IsMulticast() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
		return false
	}
	if cgnatPrefix.Contains(addr) || benchmarkPrefix.Contains(addr) || thisNetPrefix.Contains(addr) || docV6Prefix.Contains(addr) {
		return false
	}
	return true
}

func NewSafeHTTPClient(timeout time.Duration, resolver Resolver, allowLoopbackForTest bool) *http.Client {
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	dialer := &net.Dialer{Timeout: min(timeout, 3*time.Second)}
	transport := &http.Transport{
		Proxy: nil, // Never tunnel external fetches through ambient proxy variables.
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, ErrBlockedURL
			}
			hostLower := strings.ToLower(strings.TrimSpace(host))
			if !allowLoopbackForTest && isReservedHostname(hostLower) {
				platformmetrics.Default().RecordWebFetch("naive", "ssrf_blocked")
				return nil, ErrBlockedURL
			}
			var targetIP net.IP
			if ip := net.ParseIP(hostLower); ip != nil {
				if !isAllowedIP(ip, allowLoopbackForTest) {
					platformmetrics.Default().RecordWebFetch("naive", "ssrf_blocked")
					return nil, ErrBlockedURL
				}
				targetIP = ip
			} else {
				addrs, lookupErr := resolver.LookupIPAddr(ctx, hostLower)
				if lookupErr != nil || len(addrs) == 0 {
					return nil, ErrBlockedURL
				}
				for _, a := range addrs {
					if !isAllowedIP(a.IP, allowLoopbackForTest) {
						platformmetrics.Default().RecordWebFetch("naive", "ssrf_blocked")
						return nil, ErrBlockedURL
					}
				}
				targetIP = addrs[0].IP
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(targetIP.String(), port))
		},
		TLSHandshakeTimeout:   min(timeout, 3*time.Second),
		ResponseHeaderTimeout: timeout,
		MaxIdleConns:          16,
		IdleConnTimeout:       30 * time.Second,
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirectCount {
				return fmt.Errorf("%w: too many redirects", ErrFetchUnavailable)
			}
			_, _, err := ValidatePublicURL(req.Context(), req.URL.String(), resolver, allowLoopbackForTest)
			return err
		},
	}
}
