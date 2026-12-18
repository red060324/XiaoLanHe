package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/account/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

type v2AccountFakeStore struct {
	users         map[int64]entity.User
	hashes        map[int64]string
	revokedOthers int
	revokedByID   int64
	sessions      []entity.SessionRecord
}

func newV2AccountFakeStore() *v2AccountFakeStore {
	return &v2AccountFakeStore{
		users: map[int64]entity.User{
			1: {ID: 1, Username: "red", DisplayName: "Red", Bio: "", Role: auth.RoleUser, Status: "active"},
		},
		hashes: map[int64]string{
			1: "legacy:12345678",
		},
		sessions: []entity.SessionRecord{
			{ID: 10, UserAgent: "Chrome", ClientIP: "1.2.3.4", IsCurrent: true},
			{ID: 11, UserAgent: "Safari", ClientIP: "5.6.7.8", IsCurrent: false},
		},
	}
}

func (f *v2AccountFakeStore) Register(_ context.Context, username, displayName, passwordHash, _ string, _ time.Time) (entity.User, error) {
	for _, u := range f.users {
		if strings.EqualFold(u.Username, username) {
			return entity.User{}, ErrConflict
		}
	}
	u := entity.User{ID: 2, Username: username, DisplayName: displayName, Role: auth.RoleUser, Status: "active"}
	f.users[u.ID] = u
	f.hashes[u.ID] = passwordHash
	return u, nil
}
func (f *v2AccountFakeStore) FindCredential(_ context.Context, username string) (entity.User, string, error) {
	for _, u := range f.users {
		if strings.EqualFold(u.Username, username) {
			return u, f.hashes[u.ID], nil
		}
	}
	return entity.User{}, "", ErrInvalidCredentials
}
func (f *v2AccountFakeStore) ReplaceSession(context.Context, int64, string, string, time.Time) error {
	return nil
}
func (f *v2AccountFakeStore) FindSession(context.Context, string, time.Time) (auth.Principal, error) {
	return f.users[1].Principal(), nil
}
func (f *v2AccountFakeStore) RevokeSession(context.Context, string) error { return nil }
func (f *v2AccountFakeStore) UsernameExists(_ context.Context, username string) (bool, error) {
	for _, u := range f.users {
		if strings.EqualFold(u.Username, username) {
			return true, nil
		}
	}
	return false, nil
}
func (f *v2AccountFakeStore) GetUserByID(_ context.Context, id int64) (entity.User, error) {
	return f.users[id], nil
}
func (f *v2AccountFakeStore) FindCredentialByID(_ context.Context, id int64) (entity.User, string, error) {
	return f.users[id], f.hashes[id], nil
}
func (f *v2AccountFakeStore) UpdateProfile(_ context.Context, id int64, displayName, bio string) (entity.User, error) {
	u := f.users[id]
	u.DisplayName = displayName
	u.Bio = bio
	f.users[id] = u
	return u, nil
}
func (f *v2AccountFakeStore) UpdatePasswordHash(_ context.Context, id int64, hash string) error {
	f.hashes[id] = hash
	return nil
}
func (f *v2AccountFakeStore) UpdateSessionMeta(context.Context, string, string, string) error {
	return nil
}
func (f *v2AccountFakeStore) ListActiveSessions(context.Context, int64, string, time.Time) ([]entity.SessionRecord, error) {
	return f.sessions, nil
}
func (f *v2AccountFakeStore) RevokeSessionByID(_ context.Context, _ int64, sessionID int64) error {
	f.revokedByID = sessionID
	return nil
}
func (f *v2AccountFakeStore) RevokeOtherSessions(context.Context, int64, string) error {
	f.revokedOthers++
	return nil
}

type fakeRehashHasher struct{}

func (fakeRehashHasher) Hash(plain string) (string, error) { return "argon2:" + plain, nil }
func (fakeRehashHasher) Compare(encoded, plain string) error {
	if encoded == "legacy:"+plain || encoded == "argon2:"+plain {
		return nil
	}
	return errors.New("mismatch")
}
func (fakeRehashHasher) NeedsRehash(encoded string) bool {
	return strings.HasPrefix(encoded, "legacy:")
}

type fakeLimiter struct {
	failures int
	blocked  bool
}

func (l *fakeLimiter) AllowLogin(context.Context, string, string) (bool, time.Duration) {
	if l.blocked || l.failures >= 5 {
		return false, 10 * time.Minute
	}
	return true, 0
}
func (l *fakeLimiter) RecordLoginFailure(context.Context, string, string) { l.failures++ }
func (l *fakeLimiter) ResetLoginFailures(context.Context, string)         { l.failures = 0 }
func (l *fakeLimiter) AllowRegister(context.Context, string) (bool, time.Duration) {
	return !l.blocked, 10 * time.Minute
}
func (l *fakeLimiter) AllowUsernameCheck(context.Context, string) (bool, time.Duration) {
	return !l.blocked, time.Minute
}

func TestAccountV2UsernameDedupPasswordLengthRateLimitAndSessions(t *testing.T) {
	store := newV2AccountFakeStore()
	limiter := &fakeLimiter{}
	svc := NewService(store, fakeRehashHasher{}, time.Hour).WithAuthLimiter(limiter)
	ctx := context.Background()

	// Username availability check (case-insensitive dedup).
	avail, reason, err := svc.CheckUsernameAvailable(ctx, "RED", "1.2.3.4")
	if err != nil || avail || reason == "" {
		t.Fatalf("expected RED unavailable, got avail=%v reason=%q err=%v", avail, reason, err)
	}
	avail, _, err = svc.CheckUsernameAvailable(ctx, "new_player", "1.2.3.4")
	if err != nil || !avail {
		t.Fatalf("expected new_player available, got avail=%v err=%v", avail, err)
	}

	// Password length rules: < 8 rejected, > 64 rejected, 8-digit all-numbers allowed!
	if _, err := svc.Register(ctx, RegisterInput{Username: "shortpw", DisplayName: "S", Password: "1234567"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("7-char password err=%v, want ErrInvalidInput", err)
	}
	if _, err := svc.Register(ctx, RegisterInput{Username: "longpw", DisplayName: "L", Password: strings.Repeat("a", 65)}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("65-char password err=%v, want ErrInvalidInput", err)
	}
	if _, err := svc.Register(ctx, RegisterInput{Username: "digitpw", DisplayName: "D", Password: "12345678"}); err != nil {
		t.Fatalf("8-digit password should be allowed (length-only policy), err=%v", err)
	}

	// Brute-force login rate limit.
	for i := 0; i < 5; i++ {
		if _, err := svc.Login(ctx, LoginInput{Username: "red", Password: "wrongpassword", ClientIP: "1.2.3.4"}); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d err=%v", i, err)
		}
	}
	if _, err := svc.Login(ctx, LoginInput{Username: "red", Password: "12345678", ClientIP: "1.2.3.4"}); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited after 5 failures, got %v", err)
	}

	// Reset failures -> login succeeds and transparently rehashes legacy hash to argon2.
	limiter.failures = 0
	if _, err := svc.Login(ctx, LoginInput{Username: "red", Password: "12345678", ClientIP: "1.2.3.4"}); err != nil {
		t.Fatalf("valid login err=%v", err)
	}
	if store.hashes[1] != "argon2:12345678" {
		t.Fatalf("expected transparent rehash to argon2, got %q", store.hashes[1])
	}

	// Profile update + ChangePassword (revokes other sessions) + Session listing/revoke.
	p := store.users[1].Principal()
	updated, err := svc.UpdateProfile(ctx, p, "Red Gamer", "喜欢魂系与肉鸽")
	if err != nil || updated.DisplayName != "Red Gamer" || updated.Bio != "喜欢魂系与肉鸽" {
		t.Fatalf("UpdateProfile=%+v err=%v", updated, err)
	}
	if err := svc.ChangePassword(ctx, p, "12345678", "87654321", "tok-1"); err != nil {
		t.Fatalf("ChangePassword err=%v", err)
	}
	if store.hashes[1] != "argon2:87654321" || store.revokedOthers != 1 {
		t.Fatalf("hash=%q revokedOthers=%d", store.hashes[1], store.revokedOthers)
	}
	sessions, err := svc.ListSessions(ctx, p, "tok-1")
	if err != nil || len(sessions) != 2 {
		t.Fatalf("ListSessions=%+v err=%v", sessions, err)
	}
	if err := svc.RevokeSessionByID(ctx, p, 11); err != nil || store.revokedByID != 11 {
		t.Fatalf("RevokeSessionByID err=%v id=%d", err, store.revokedByID)
	}
}
