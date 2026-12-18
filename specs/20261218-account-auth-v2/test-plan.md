# Account & Auth v2 Test Plan

## Backend Unit Tests (`go test -race ./internal/account/... ./migrations/postgres/...`)
- **Argon2id + Bcrypt HybridHasher (`repository/password/argon2_test.go`)**:
  - `Hash` produces `$argon2id$...` and verifies with `Compare`.
  - Legacy `$2a$` bcrypt hash verifies with `Compare` and reports `NeedsRehash == true`.
  - Wrong password fails verification.
- **Validation, Rate Limit, Profile, Password Change & Sessions (`usecase/service_test.go`, `entry/http_test.go`)**:
  - Duplicate username (case-insensitive) returns `409 Conflict`.
  - Passwords `< 8` chars, `> 64` chars, or containing control characters return `400 Bad Request`; length-only valid passwords (`12345678`, `Abcd1234`) succeed.
  - Exceeding login failure threshold returns `429 Too Many Requests` with `Retry-After`.
  - `ChangePassword` rejects wrong old password, rejects same password, updates hash, and revokes all other sessions while keeping current session valid.
  - `UpdateProfile` updates `displayName` and `bio`.
  - `ListSessions` / `RevokeSession` / `RevokeOtherSessions` enforce ownership and return accurate `isCurrent`.

## Frontend Unit Tests (`make web-test`)
- `App.test.tsx` / `AccountSettings.test.tsx`:
  - Registration shows password strength indicator, validates confirm password mismatch, and checks username availability.
  - Password visibility toggle switches input type between `password` and `text`.
  - Account settings updates profile (`displayName`, `bio`), changes password, lists active sessions, and revokes other devices.

## Gates & Live Verification
- `make fmt-check && make vet && make architecture && make hooks && make spec-drift`
- `make web-test && make web-build` (entry bundle `<= 512,000` bytes).
- Post-merge ECS check: `003_account_auth_v2.sql` applied, `/healthz` OK, register/login/sessions verified live.
