# Account & Auth v2 Technical Plan (Phase 1)

## 1. Database Migration (`migrations/postgres/003_account_auth_v2.sql`)
```sql
ALTER TABLE user_account
    ALTER COLUMN password_hash TYPE VARCHAR(255),
    ADD COLUMN IF NOT EXISTS bio VARCHAR(280) NOT NULL DEFAULT '';

ALTER TABLE user_session
    ADD COLUMN IF NOT EXISTS user_agent VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS client_ip VARCHAR(64) NOT NULL DEFAULT '';
```

## 2. Password Hashing (`internal/account/repository/password/argon2.go`)
- Implement `HybridHasher` (implements `usecase.PasswordHasher`):
  - `Hash(plain)`: generates 16-byte crypto random salt, hashes with `argon2.IDKey` (`time=2`, `memory=16*1024`, `threads=1`, `keyLen=32`), encodes in standard PHC string format `$argon2id$v=19$m=16384,t=2,p=1$<salt_b64>$<hash_b64>`.
  - `Compare(encoded, plain)`:
    - If `encoded` starts with `$argon2id$` -> parse PHC params + constant-time `subtle.ConstantTimeCompare`.
    - Else (`$2a$` / `$2b$` legacy bcrypt) -> verify via `bcrypt.CompareHashAndPassword`.
  - `NeedsRehash(encoded) bool`: returns `true` for legacy bcrypt hashes so `Service.Login` transparently upgrades legacy hashes to Argon2id after successful login.

## 3. Password & Username Validation (`internal/account/usecase/service.go`)
- Username: `^[a-z0-9_]{3,32}$` (case-insensitive normalized to lowercase, DB unique index `uk_user_account_name_normalized`).
- Password (`validateNewPassword`):
  - Length: `8 <= utf8.RuneCountInString(pw) <= 64` (and `len(pw) <= 128` bytes).
  - No leading/trailing-only whitespace or ASCII control chars.
  - Character classes: count presence of `letter`, `digit`, `symbol`; require `>= 2` classes.

## 4. Redis Brute-Force Rate Limiter (`internal/account/repository/redis/limiter.go`)
- Clean `AuthLimiter` interface in `usecase`:
  - `AllowLogin(ctx, ip, username) (allowed bool, retryAfter time.Duration)`
  - `RecordLoginFailure(ctx, ip, username)`
  - `ResetLoginFailures(ctx, username)`
  - `AllowRegister(ctx, ip) (allowed bool, retryAfter time.Duration)`
  - `AllowUsernameCheck(ctx, ip) (allowed bool, retryAfter time.Duration)`
- Redis keys (fail-open if Redis is temporarily unavailable):
  - `<prefix>:auth:login_fail:user:<username>` (INCR + EXPIRE 15m, limit 5)
  - `<prefix>:auth:login_fail:ip:<ip>` (INCR + EXPIRE 15m, limit 20)
  - `<prefix>:auth:register:ip:<ip>` (INCR + EXPIRE 1h, limit 5)
  - `<prefix>:auth:check_user:ip:<ip>` (INCR + EXPIRE 1m, limit 30)

## 5. Multi-Device Sessions & Account APIs (`internal/account/entry/http.go`)
- `GET /api/auth/username-available?username=...` -> `{ available: bool, reason?: string }`
- `POST /api/auth/register` & `POST /api/auth/login` -> record `clientIP` and truncated `User-Agent` (<= 255 chars) into `user_session`; return `429` + `Retry-After` on rate limit.
- `GET /api/me` -> returns `{ user: { id, username, displayName, bio, role } }`.
- `PUT /api/account/profile` (RequireOrigin + RequireAuth) -> updates `displayName`, `bio`.
- `PUT /api/account/password` (RequireOrigin + RequireAuth) -> verifies `currentPassword`, validates `newPassword`, updates hash, revokes all other sessions (`token_hash <> currentTokenHash`).
- `GET /api/account/sessions` (RequireAuth) -> lists active sessions (`id`, `userAgent`, `clientIp`, `createdAt`, `lastSeenAt`, `expiresAt`, `isCurrent`).
- `DELETE /api/account/sessions/:id` (RequireOrigin + RequireAuth) -> revokes a single session owned by the user.
- `POST /api/account/sessions/revoke-others` (RequireOrigin + RequireAuth) -> revokes all sessions except the current one.

## 6. Frontend (`frontend/xiaolanhe-web/src/`)
- Update `lib/api.ts` with `checkUsernameAvailable`, `updateAccountProfile`, `changeAccountPassword`, `listAccountSessions`, `revokeAccountSession`, `revokeOtherAccountSessions`, and `bio` on `User`.
- Upgrade `AccountSettings.tsx` (and login/register form in `App.tsx`) with:
  - Centered modern auth card with password show/hide toggle, live username availability check, confirm password, live strength meter (`弱 / 中 / 强`) + rule checklist, and return-to-previous-view on auth success.
  - Account settings panels for Profile (`昵称 / 简介`), Security (`修改密码`), and Active Devices (`在线设备与会话管理`).
