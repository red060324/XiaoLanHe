package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/account/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

var (
	ErrInvalidInput       = errors.New("invalid account input")
	ErrConflict           = errors.New("account conflict")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUnauthenticated    = auth.ErrUnauthenticated
	ErrNotFound           = errors.New("account resource not found")
	ErrRateLimited        = errors.New("rate limit exceeded")
)

type RateLimitError struct {
	RetryAfter time.Duration
}

func (e RateLimitError) Error() string { return ErrRateLimited.Error() }
func (e RateLimitError) Unwrap() error { return ErrRateLimited }

var usernamePattern = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

const (
	MinPasswordLength = 8
	MaxPasswordLength = 64
	dummyPasswordHash = "$2a$12$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
)

type Store interface {
	Register(context.Context, string, string, string, string, time.Time) (entity.User, error)
	FindCredential(context.Context, string) (entity.User, string, error)
	ReplaceSession(context.Context, int64, string, string, time.Time) error
	FindSession(context.Context, string, time.Time) (auth.Principal, error)
	RevokeSession(context.Context, string) error
}

// V2Store is an optional extension implemented by the PostgreSQL store for Auth v2 capabilities.
type V2Store interface {
	UsernameExists(ctx context.Context, username string) (bool, error)
	GetUserByID(ctx context.Context, userID int64) (entity.User, error)
	FindCredentialByID(ctx context.Context, userID int64) (entity.User, string, error)
	UpdateProfile(ctx context.Context, userID int64, displayName, bio string) (entity.User, error)
	UpdatePasswordHash(ctx context.Context, userID int64, passwordHash string) error
	UpdateSessionMeta(ctx context.Context, tokenHash, userAgent, clientIP string) error
	ListActiveSessions(ctx context.Context, userID int64, currentTokenHash string, now time.Time) ([]entity.SessionRecord, error)
	RevokeSessionByID(ctx context.Context, userID, sessionID int64) error
	RevokeOtherSessions(ctx context.Context, userID int64, currentTokenHash string) error
}

type PasswordHasher interface {
	Hash(string) (string, error)
	Compare(string, string) error
}

type RehashableHasher interface {
	NeedsRehash(encoded string) bool
}

type AuthLimiter interface {
	AllowLogin(ctx context.Context, ip, username string) (bool, time.Duration)
	RecordLoginFailure(ctx context.Context, ip, username string)
	ResetLoginFailures(ctx context.Context, username string)
	AllowRegister(ctx context.Context, ip string) (bool, time.Duration)
	AllowUsernameCheck(ctx context.Context, ip string) (bool, time.Duration)
}

type RegisterInput struct {
	Username, DisplayName, Password string
	UserAgent, ClientIP             string
}

type LoginInput struct {
	Username, Password, CurrentToken string
	UserAgent, ClientIP              string
}

type Session struct {
	User      entity.User
	Token     string
	ExpiresAt time.Time
}

type Service struct {
	store    Store
	hasher   PasswordHasher
	limiter  AuthLimiter
	now      func() time.Time
	newToken func() (string, error)
	ttl      time.Duration
}

func NewService(store Store, hasher PasswordHasher, ttl time.Duration) *Service {
	return &Service{store: store, hasher: hasher, now: time.Now, newToken: generateToken, ttl: ttl}
}

func (s *Service) WithAuthLimiter(limiter AuthLimiter) *Service {
	s.limiter = limiter
	return s
}

func (s *Service) CheckUsernameAvailable(ctx context.Context, rawUsername, clientIP string) (bool, string, error) {
	if s.limiter != nil {
		if ok, retry := s.limiter.AllowUsernameCheck(ctx, clientIP); !ok {
			return false, "", RateLimitError{RetryAfter: retry}
		}
	}
	username := strings.ToLower(strings.TrimSpace(rawUsername))
	if !usernamePattern.MatchString(username) {
		return false, "用户名需为 3-32 位小写字母、数字或下划线", nil
	}
	v2, ok := s.store.(V2Store)
	if !ok {
		return true, "", nil
	}
	exists, err := v2.UsernameExists(ctx, username)
	if err != nil {
		return false, "", err
	}
	if exists {
		return false, "该用户名已被占用", nil
	}
	return true, "", nil
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (Session, error) {
	if s.limiter != nil {
		if ok, retry := s.limiter.AllowRegister(ctx, in.ClientIP); !ok {
			return Session{}, RateLimitError{RetryAfter: retry}
		}
	}
	username, displayName, err := validateRegistration(in)
	if err != nil {
		return Session{}, err
	}
	passwordHash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return Session{}, err
	}
	token, err := s.newToken()
	if err != nil {
		return Session{}, err
	}
	tokenHash := hashToken(token)
	expiresAt := s.now().Add(s.ttl)
	user, err := s.store.Register(ctx, username, displayName, passwordHash, tokenHash, expiresAt)
	if err != nil {
		return Session{}, err
	}
	if v2, ok := s.store.(V2Store); ok && (in.UserAgent != "" || in.ClientIP != "") {
		_ = v2.UpdateSessionMeta(ctx, tokenHash, truncateMeta(in.UserAgent, 255), truncateMeta(in.ClientIP, 64))
	}
	return Session{User: user, Token: token, ExpiresAt: expiresAt}, nil
}

func (s *Service) Login(ctx context.Context, in LoginInput) (Session, error) {
	username := strings.ToLower(strings.TrimSpace(in.Username))
	if s.limiter != nil {
		if ok, retry := s.limiter.AllowLogin(ctx, in.ClientIP, username); !ok {
			return Session{}, RateLimitError{RetryAfter: retry}
		}
	}
	if !usernamePattern.MatchString(username) || len(in.Password) < MinPasswordLength || len(in.Password) > 72 {
		_ = s.hasher.Compare(dummyPasswordHash, in.Password)
		if s.limiter != nil {
			s.limiter.RecordLoginFailure(ctx, in.ClientIP, username)
		}
		return Session{}, ErrInvalidCredentials
	}
	user, passwordHash, err := s.store.FindCredential(ctx, username)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			_ = s.hasher.Compare(dummyPasswordHash, in.Password)
			if s.limiter != nil {
				s.limiter.RecordLoginFailure(ctx, in.ClientIP, username)
			}
			return Session{}, ErrInvalidCredentials
		}
		return Session{}, err
	}
	passwordErr := s.hasher.Compare(passwordHash, in.Password)
	if user.Status != "active" || passwordErr != nil {
		if s.limiter != nil {
			s.limiter.RecordLoginFailure(ctx, in.ClientIP, username)
		}
		return Session{}, ErrInvalidCredentials
	}
	if s.limiter != nil {
		s.limiter.ResetLoginFailures(ctx, username)
	}
	// Transparently upgrade legacy bcrypt hashes to Argon2id on successful login.
	if rh, ok := s.hasher.(RehashableHasher); ok && rh.NeedsRehash(passwordHash) {
		if v2, hasV2 := s.store.(V2Store); hasV2 {
			if upgraded, hashErr := s.hasher.Hash(in.Password); hashErr == nil {
				_ = v2.UpdatePasswordHash(ctx, user.ID, upgraded)
			}
		}
	}
	token, err := s.newToken()
	if err != nil {
		return Session{}, err
	}
	newTokenHash := hashToken(token)
	expiresAt := s.now().Add(s.ttl)
	currentTokenHash := ""
	if in.CurrentToken != "" {
		currentTokenHash = hashToken(in.CurrentToken)
	}
	if err := s.store.ReplaceSession(ctx, user.ID, currentTokenHash, newTokenHash, expiresAt); err != nil {
		return Session{}, err
	}
	if v2, ok := s.store.(V2Store); ok && (in.UserAgent != "" || in.ClientIP != "") {
		_ = v2.UpdateSessionMeta(ctx, newTokenHash, truncateMeta(in.UserAgent, 255), truncateMeta(in.ClientIP, 64))
	}
	return Session{User: user, Token: token, ExpiresAt: expiresAt}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (auth.Principal, error) {
	if token == "" {
		return auth.Principal{}, ErrUnauthenticated
	}
	principal, err := s.store.FindSession(ctx, hashToken(token), s.now())
	if err != nil {
		if errors.Is(err, ErrUnauthenticated) {
			return auth.Principal{}, ErrUnauthenticated
		}
		return auth.Principal{}, err
	}
	return principal, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.store.RevokeSession(ctx, hashToken(token))
}

func (s *Service) GetProfile(ctx context.Context, principal auth.Principal) (entity.User, error) {
	if principal.UserID <= 0 {
		return entity.User{}, ErrUnauthenticated
	}
	v2, ok := s.store.(V2Store)
	if !ok {
		return entity.User{
			ID:          principal.UserID,
			Username:    principal.Username,
			DisplayName: principal.DisplayName,
			Role:        principal.Role,
			Status:      "active",
		}, nil
	}
	return v2.GetUserByID(ctx, principal.UserID)
}

func (s *Service) UpdateProfile(ctx context.Context, principal auth.Principal, displayName, bio string) (entity.User, error) {
	if principal.UserID <= 0 {
		return entity.User{}, ErrUnauthenticated
	}
	displayName = strings.TrimSpace(displayName)
	bio = strings.TrimSpace(bio)
	if utf8.RuneCountInString(displayName) < 1 || utf8.RuneCountInString(displayName) > 32 || utf8.RuneCountInString(bio) > 280 {
		return entity.User{}, ErrInvalidInput
	}
	v2, ok := s.store.(V2Store)
	if !ok {
		return entity.User{}, ErrInvalidInput
	}
	return v2.UpdateProfile(ctx, principal.UserID, displayName, bio)
}

func (s *Service) ChangePassword(ctx context.Context, principal auth.Principal, currentPassword, newPassword, currentToken string) error {
	if principal.UserID <= 0 {
		return ErrUnauthenticated
	}
	if !validatePasswordLength(newPassword) || currentPassword == "" || currentPassword == newPassword {
		return ErrInvalidInput
	}
	v2, ok := s.store.(V2Store)
	if !ok {
		return ErrInvalidInput
	}
	user, passwordHash, err := v2.FindCredentialByID(ctx, principal.UserID)
	if err != nil {
		return err
	}
	if user.Status != "active" || s.hasher.Compare(passwordHash, currentPassword) != nil {
		return ErrInvalidCredentials
	}
	nextHash, err := s.hasher.Hash(newPassword)
	if err != nil {
		return err
	}
	if err := v2.UpdatePasswordHash(ctx, principal.UserID, nextHash); err != nil {
		return err
	}
	// Revoke all other sessions on password change while keeping the active session alive.
	if currentToken != "" {
		_ = v2.RevokeOtherSessions(ctx, principal.UserID, hashToken(currentToken))
	}
	return nil
}

func (s *Service) ListSessions(ctx context.Context, principal auth.Principal, currentToken string) ([]entity.SessionRecord, error) {
	if principal.UserID <= 0 {
		return nil, ErrUnauthenticated
	}
	v2, ok := s.store.(V2Store)
	if !ok {
		return []entity.SessionRecord{}, nil
	}
	currentHash := ""
	if currentToken != "" {
		currentHash = hashToken(currentToken)
	}
	return v2.ListActiveSessions(ctx, principal.UserID, currentHash, s.now())
}

func (s *Service) RevokeSessionByID(ctx context.Context, principal auth.Principal, sessionID int64) error {
	if principal.UserID <= 0 {
		return ErrUnauthenticated
	}
	if sessionID <= 0 {
		return ErrInvalidInput
	}
	v2, ok := s.store.(V2Store)
	if !ok {
		return ErrInvalidInput
	}
	return v2.RevokeSessionByID(ctx, principal.UserID, sessionID)
}

func (s *Service) RevokeOtherSessions(ctx context.Context, principal auth.Principal, currentToken string) error {
	if principal.UserID <= 0 {
		return ErrUnauthenticated
	}
	if currentToken == "" {
		return ErrUnauthenticated
	}
	v2, ok := s.store.(V2Store)
	if !ok {
		return ErrInvalidInput
	}
	return v2.RevokeOtherSessions(ctx, principal.UserID, hashToken(currentToken))
}

func validateRegistration(in RegisterInput) (string, string, error) {
	username := strings.ToLower(strings.TrimSpace(in.Username))
	displayName := strings.TrimSpace(in.DisplayName)
	if !usernamePattern.MatchString(username) ||
		utf8.RuneCountInString(displayName) < 1 ||
		utf8.RuneCountInString(displayName) > 64 ||
		!validatePasswordLength(in.Password) {
		return "", "", ErrInvalidInput
	}
	return username, displayName, nil
}

func validatePasswordLength(password string) bool {
	n := utf8.RuneCountInString(password)
	if n < MinPasswordLength || n > MaxPasswordLength || len(password) > 128 {
		return false
	}
	for _, r := range password {
		if r < 32 || r == 127 {
			return false
		}
	}
	return true
}

func truncateMeta(value string, max int) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) <= max {
		return trimmed
	}
	return trimmed[:max]
}

func generateToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
