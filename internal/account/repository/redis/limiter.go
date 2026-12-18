package redis

import (
	"context"
	"fmt"
	"strings"
	"time"

	redisclient "github.com/redis/go-redis/v9"
)

const (
	loginUserMaxFailures = 5
	loginIPMaxFailures   = 20
	loginWindow          = 15 * time.Minute

	registerIPMaxCount = 5
	registerWindow     = 1 * time.Hour

	checkUserIPMaxCount = 30
	checkUserWindow     = 1 * time.Minute
)

// AuthLimiter implements fail-open Redis rate limiting for login, register, and username checks.
type AuthLimiter struct {
	client *redisclient.Client
	prefix string
}

func NewAuthLimiter(client *redisclient.Client, keyPrefix string) *AuthLimiter {
	prefix := strings.TrimSpace(keyPrefix)
	if prefix == "" {
		prefix = "xlh"
	}
	return &AuthLimiter{client: client, prefix: prefix}
}

func (l *AuthLimiter) loginUserKey(username string) string {
	return fmt.Sprintf("%s:auth:login_fail:user:%s", l.prefix, strings.ToLower(strings.TrimSpace(username)))
}

func (l *AuthLimiter) loginIPKey(ip string) string {
	return fmt.Sprintf("%s:auth:login_fail:ip:%s", l.prefix, strings.TrimSpace(ip))
}

func (l *AuthLimiter) registerIPKey(ip string) string {
	return fmt.Sprintf("%s:auth:register:ip:%s", l.prefix, strings.TrimSpace(ip))
}

func (l *AuthLimiter) checkUserIPKey(ip string) string {
	return fmt.Sprintf("%s:auth:check_user:ip:%s", l.prefix, strings.TrimSpace(ip))
}

func (l *AuthLimiter) AllowLogin(ctx context.Context, ip, username string) (bool, time.Duration) {
	if l == nil || l.client == nil {
		return true, 0
	}
	if ok, retry := l.underLimit(ctx, l.loginUserKey(username), loginUserMaxFailures); !ok {
		return false, retry
	}
	if ip != "" {
		if ok, retry := l.underLimit(ctx, l.loginIPKey(ip), loginIPMaxFailures); !ok {
			return false, retry
		}
	}
	return true, 0
}

func (l *AuthLimiter) RecordLoginFailure(ctx context.Context, ip, username string) {
	if l == nil || l.client == nil {
		return
	}
	if strings.TrimSpace(username) != "" {
		l.incrWithTTL(ctx, l.loginUserKey(username), loginWindow)
	}
	if strings.TrimSpace(ip) != "" {
		l.incrWithTTL(ctx, l.loginIPKey(ip), loginWindow)
	}
}

func (l *AuthLimiter) ResetLoginFailures(ctx context.Context, username string) {
	if l == nil || l.client == nil || strings.TrimSpace(username) == "" {
		return
	}
	_ = l.client.Del(ctx, l.loginUserKey(username)).Err()
}

func (l *AuthLimiter) AllowRegister(ctx context.Context, ip string) (bool, time.Duration) {
	if l == nil || l.client == nil || strings.TrimSpace(ip) == "" {
		return true, 0
	}
	return l.consumeSlot(ctx, l.registerIPKey(ip), registerIPMaxCount, registerWindow)
}

func (l *AuthLimiter) AllowUsernameCheck(ctx context.Context, ip string) (bool, time.Duration) {
	if l == nil || l.client == nil || strings.TrimSpace(ip) == "" {
		return true, 0
	}
	return l.consumeSlot(ctx, l.checkUserIPKey(ip), checkUserIPMaxCount, checkUserWindow)
}

func (l *AuthLimiter) underLimit(ctx context.Context, key string, limit int64) (bool, time.Duration) {
	val, err := l.client.Get(ctx, key).Int64()
	if err != nil {
		return true, 0 // fail-open on cache miss or Redis error
	}
	if val < limit {
		return true, 0
	}
	ttl, err := l.client.TTL(ctx, key).Result()
	if err != nil || ttl <= 0 {
		ttl = loginWindow
	}
	return false, ttl
}

func (l *AuthLimiter) incrWithTTL(ctx context.Context, key string, window time.Duration) {
	n, err := l.client.Incr(ctx, key).Result()
	if err != nil {
		return
	}
	if n == 1 {
		_ = l.client.Expire(ctx, key, window).Err()
	}
}

func (l *AuthLimiter) consumeSlot(ctx context.Context, key string, limit int64, window time.Duration) (bool, time.Duration) {
	n, err := l.client.Incr(ctx, key).Result()
	if err != nil {
		return true, 0 // fail-open
	}
	if n == 1 {
		_ = l.client.Expire(ctx, key, window).Err()
	}
	if n > limit {
		ttl, err := l.client.TTL(ctx, key).Result()
		if err != nil || ttl <= 0 {
			ttl = window
		}
		return false, ttl
	}
	return true, 0
}
