# Account & Authentication v2 Spec (Phase 1)

## 1. Background & Goals
XiaoLanHe's authentication foundation already uses server-side sessions (`HttpOnly` cookie + `RequireOrigin` CSRF check) and case-insensitive username uniqueness (`uk_user_account_name_normalized`). Phase 1 hardens security and completes the account lifecycle without introducing any external IdP container:

1. **Username Deduplication & Validation**:
   - Keep case-insensitive unique username enforcement (`^[a-z0-9_]{3,32}$`, `LOWER(user_name)` unique index -> `409 Conflict` with clear Chinese error message「该用户名已被占用」).
   - Provide `GET /api/auth/username-available?username=...` (rate-limited by IP) for real-time registration feedback.
2. **Password Length & Argon2id Upgrade**:
   - Enforce **`8 ~ 64` characters** on registration and password change (no ASCII control characters; no mandatory character-class complexity rules per user preference & NIST SP 800-63B; UI shows a helpful non-blocking strength indicator).
   - Upgrade password hashing to **Argon2id** (`golang.org/x/crypto/argon2`, OWASP-tuned for 2C2G: `m=16384 KiB`, `t=2`, `p=1`) while maintaining seamless backward-compatible verification for existing `bcrypt` hashes (auto-rehash to Argon2id on successful login).
3. **Redis Brute-Force & Abuse Rate Limiting**:
   - Sliding/fixed-window Redis limiter on:
     - `POST /api/auth/login`: max **5 failed attempts per 15 minutes** per `(username)` AND max **20 attempts per 15 minutes** per `IP` -> returns `429 Too Many Requests` with `Retry-After` header. Successful login resets the username failure counter.
     - `POST /api/auth/register`: max **5 registrations per hour** per `IP`.
     - `GET /api/auth/username-available`: max **30 checks per minute** per `IP`.
   - Login failure responses remain intentionally generic (`invalid_credentials` / 「用户名或密码错误」) to prevent username enumeration.
4. **Complete Account Lifecycle & Multi-Device Session Management**:
   - **Profile editing** (`PUT /api/account/profile`): update `displayName` (1~32 runes) and `bio` (0~280 runes).
   - **Change password** (`PUT /api/account/password`): verify current password, validate new password rules (must differ from old), re-hash with Argon2id, and **automatically revoke all other active sessions** while keeping the current session alive.
   - **Active sessions management** (`GET /api/account/sessions`, `DELETE /api/account/sessions/:id`, `POST /api/account/sessions/revoke-others`): record `user_agent` and `client_ip` per session, list active devices with `isCurrent` indicator, revoke individual sessions or all other devices with one click.
5. **Modern Auth & Account Center UI**:
   - Clean centered authentication card on login/register with:
     - Username format hint & live availability check on register;
     - Password show/hide eye toggle;
     - Live password strength meter (`弱 / 中 / 强`) + rule checklist (`8-64 位`, `包含字母和数字/符号`);
     - Confirm-password field on register;
     - Seamless return to the previous view after login/register.
   - Account Center tabs/sections for Profile (`昵称 / 个人简介`), Security (`修改密码`), and Devices (`登录设备与会话管理`).

## 2. Non-Goals (Deferred to Phase 2)
- Email binding / Email OTP / Forgot-password email flow (awaits ICP filing & SMTP setup).
- OAuth2 third-party login (GitHub / Steam OpenID) and Passkeys.
- Switching `XLH_COOKIE_SECURE=true` (awaits ICP filing & HTTPS).

## 3. Acceptance Criteria
- Registering a duplicate username (including different casing like `Red` vs `red`) returns `409 Conflict` with a clear message.
- Registering with `< 8` chars, `> 64` chars, or all-digit password (`12345678`) is rejected with `400 Bad Request`.
- 5 consecutive failed logins trigger `429 Too Many Requests` with `Retry-After`.
- Changing password verifies old password, updates hash to Argon2id, and revokes all other sessions (other session tokens immediately get `401`).
- Listing sessions shows `userAgent`, `clientIp`, `lastSeenAt`, `isCurrent`; revoking a session invalidates that token.
- All Go tests, repository gates (`fmt-check`, `vet`, `architecture`, `hooks`, `spec-drift`), frontend Vitest tests, and entry bundle budget (`<= 512 KB`) pass.
