package config

import (
	"encoding/hex"
	"errors"
	"net/netip"
	"os"
	"strings"
)

// MaxAIQuotaTrustedProxies bounds both the configuration and gate copies
// within the application's 64 KiB budget for additional resident state.
const MaxAIQuotaTrustedProxies = 1024

type AIQuotaConfig struct {
	Enabled        bool
	Secret         [32]byte
	TrustedProxies []netip.Addr
}

func (AIQuotaConfig) String() string     { return "AIQuotaConfig(redacted)" }
func (q AIQuotaConfig) GoString() string { return q.String() }

func loadAIQuota(otherSecrets ...string) (AIQuotaConfig, error) {
	var q AIQuotaConfig
	switch strings.ToLower(env("XLH_AI_QUOTA_ENABLED", "false")) {
	case "false":
		return q, nil
	case "true":
		q.Enabled = true
	default:
		return AIQuotaConfig{}, errors.New("XLH_AI_QUOTA_ENABLED must be true or false")
	}
	key := os.Getenv("XLH_AI_QUOTA_SECRET")
	if len(key) != 64 {
		return AIQuotaConfig{}, errors.New("XLH_AI_QUOTA_SECRET must be 32 random bytes encoded in hex")
	}
	if _, err := hex.Decode(q.Secret[:], []byte(key)); err != nil || q.Secret == [32]byte{} {
		return AIQuotaConfig{}, errors.New("invalid XLH_AI_QUOTA_SECRET")
	}
	for _, other := range otherSecrets {
		if strings.EqualFold(key, other) {
			return AIQuotaConfig{}, errors.New("XLH_AI_QUOTA_SECRET must be independent")
		}
	}
	if raw := strings.TrimSpace(os.Getenv("XLH_AI_QUOTA_TRUSTED_PROXIES")); raw != "" {
		n := 1 + strings.Count(raw, ",")
		if n > MaxAIQuotaTrustedProxies {
			return AIQuotaConfig{}, errors.New("XLH_AI_QUOTA_TRUSTED_PROXIES exceeds 1024 addresses")
		}
		q.TrustedProxies = make([]netip.Addr, 0, n)
		for _, s := range strings.Split(raw, ",") {
			ip, err := netip.ParseAddr(strings.TrimSpace(s))
			if err != nil || ip.Zone() != "" || ip.Unmap().IsUnspecified() {
				return AIQuotaConfig{}, errors.New("XLH_AI_QUOTA_TRUSTED_PROXIES requires exact IP addresses")
			}
			q.TrustedProxies = append(q.TrustedProxies, ip.Unmap())
		}
	}
	return q, nil
}
