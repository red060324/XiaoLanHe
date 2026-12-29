package config

import (
	"fmt"
	"strings"
	"testing"
)

func TestQuotaConfig(t *testing.T) {
	key := strings.Repeat("25b64c31", 8)
	t.Setenv("XLH_AI_QUOTA_ENABLED", "")
	t.Setenv("XLH_AI_QUOTA_SECRET", "")
	t.Setenv("XLH_AI_QUOTA_TRUSTED_PROXIES", "")
	if c, err := loadAIQuota(); err != nil || c.Enabled {
		t.Fatalf("default %v", err)
	}
	t.Setenv("XLH_AI_QUOTA_ENABLED", "maybe")
	if _, err := loadAIQuota(); err == nil {
		t.Error("invalid switch")
	}
	t.Setenv("XLH_AI_QUOTA_ENABLED", "true")
	for _, s := range []string{"", key[1:], strings.Repeat("g", 64), strings.Repeat("0", 64), key + "\n"} {
		t.Setenv("XLH_AI_QUOTA_SECRET", s)
		if _, err := loadAIQuota(); err == nil || strings.Contains(err.Error(), key) {
			t.Fatalf("unsafe validation")
		}
	}
	t.Setenv("XLH_AI_QUOTA_SECRET", key)
	if _, err := loadAIQuota(key); err == nil || strings.Contains(err.Error(), key) {
		t.Fatal("reused secret")
	}
	for _, s := range []string{"*", "127.0.0.0/8", "::", "::ffff:0.0.0.0", "127.0.0.1,", "fe80::1%a", "203.0.113.1:3"} {
		t.Setenv("XLH_AI_QUOTA_TRUSTED_PROXIES", s)
		if _, err := loadAIQuota(); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	t.Setenv("XLH_AI_QUOTA_TRUSTED_PROXIES", "::ffff:10.0.0.2, 2001:db8::2")
	q, err := loadAIQuota()
	if err != nil || !q.Enabled || q.Secret[0] != 0x25 || len(q.TrustedProxies) != 2 || q.TrustedProxies[0].String() != "10.0.0.2" {
		t.Fatal("valid config rejected")
	}
	if strings.Contains(fmt.Sprintf("%#v", q), "0x25") {
		t.Fatal("secret in config debug output")
	}
}

func TestTrustedProxiesAreBounded(t *testing.T) {
	t.Setenv("XLH_AI_QUOTA_ENABLED", "true")
	t.Setenv("XLH_AI_QUOTA_SECRET", strings.Repeat("6a", 32))
	const envName = "XLH_AI_QUOTA_TRUSTED_PROXIES"
	t.Setenv(envName, strings.Repeat("10.1.1.1,", 1024)+"10.1.1.2")
	if _, err := loadAIQuota(); err == nil {
		t.Fatal("unbounded proxy state")
	}
	t.Setenv(envName, strings.Repeat("10.1.1.1,", 1023)+"10.1.1.2")
	if cfg, err := loadAIQuota(); err != nil || cap(cfg.TrustedProxies) != 1024 {
		t.Fatal("must fit two bounded proxy arrays")
	}
}
