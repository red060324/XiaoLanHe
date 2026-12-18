# Account & Auth v2 Tasks (Phase 1)

- [x] Cut feature branch `feat/account-auth-v2` from `master`
- [x] Write Spec Pack (`spec.md`, `plan.md`, `tasks.md`, `test-plan.md`) for user review
- [x] Add `migrations/postgres/003_account_auth_v2.sql` (`password_hash VARCHAR(255)`, `bio`, session `user_agent`/`client_ip`)
- [x] Implement `HybridHasher` (Argon2id + legacy bcrypt verify + `NeedsRehash`) and unit tests
- [x] Implement Redis `AuthLimiter` (login/register/username-check brute-force protection) and unit tests
- [x] Upgrade `internal/account/entity`, `usecase`, `repository/postgres`, `entry/http`, and `cmd/xiaolanhe/main.go` (username availability, password rules, profile edit, change password + revoke others, multi-device session list/revoke)
- [x] Upgrade frontend `api.ts`, login/register auth UI, `AccountSettings.tsx`, and `styles.css`
- [x] Add Go & Vitest unit tests and pass all PRE_MERGE gates (`fmt-check`, `vet`, `architecture`, `hooks`, `spec-drift`, `go test -race`, `make web-test`, `make web-build`)
- [ ] Open PR to `master`, merge on green, and verify live ECS auto-deploy
