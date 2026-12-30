# Tasks: Notify Templates & Channels Tenant Scoping + Cloud SMS Fields

> Cross-session rule: Check off `[x]` immediately after verifying each phase. When resuming in a new session, start at the first `[ ]` item.

## Phase 1: Contract & Paired Migrations (`rbac-contract-migration`)
- [x] Run `node .agents/skills/rbac-verify/scripts/preflight.mjs` to lock migration version (`000025`) & verify permission IDs
- [x] Update `contracts/openapi.yaml` (`NotifyChannel`, `NotifyTemplate`, `NotifyTemplateSave`, and operation summaries)
- [x] Create `db/migrations/postgres/000025_tenant_notify.{up,down}.sql`
- [x] Create `db/migrations/mysql/000025_tenant_notify.{up,down}.sql`
- [x] Verify migration filename parity (`cd backends/go && go test ./internal/infra/db/...`)

## Phase 2: Go Backend & Contract Parity
- [x] Move `NotifyChannel` & `NotifyTemplate` to tenant-scoped models in `backends/go/internal/model/models.go` and add `SignName` / `ProviderTemplateID`
- [x] Update `backends/go/internal/pkg/notify/` (`Message`, `WebhookSMSDriver`, `ConsoleDriver`, unit tests)
- [x] Update `backends/go/internal/module/notify/notify.go` (tenant CRUD, platform fallback on list & send, sanitized fallback channels, SMS cloud fields)
- [x] Pass `cd backends/go && go vet ./... && go test -count=1 ./...`
- [x] Expand integration tests in `backends/go/test/integration/notify_test.go` and `security_and_isolation_test.go`

## Phase 3: Web API & Pro Pages (`rbac-frontend-page`)
- [x] Run `cd web && pnpm gen:api`
- [x] Update `web/src/i18n/locales/{zh-CN,en-US}.ts`
- [x] Update `web/src/features/message/templates/index.tsx` (cloud SMS fields, scope badges, one-click override)
- [x] Update `web/src/features/message/channels/index.tsx` (platform fallback display & tenant delete-to-revert)

## Phase 4: Full L-Tier Verification (`rbac-verify`)
- [x] Pass `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`
- [x] Pass Go `go vet ./...`, unit tests, and embedded PostgreSQL integration tests (`./test/integration/`)
- [x] Pass Web `pnpm build`, `pnpm lint`, `pnpm test`, and advisory `pnpm knip`

## Phase 5: Living Spec Sync & Archive
- [x] Update `docs/specs/notify.md`, `docs/specs/core-rbac.md`, `AGENTS.md`, and `db/AGENTS.md`
- [x] Record verification outputs below and move change directory to `docs/changes/archive/`

## Session Handoff & Verification Log

- **Last Updated**: 2026-12-30
- **Notes / Decisions**: Confirmed tenant scoping for both templates and channels plus cloud SMS fields (`signName`, `providerTemplateId`). Platform fallback channels shown to regular tenants are strictly redacted (zero host/port/endpoint/credentials disclosed).
- **Verification Output**:
  - `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`: exit 0 (`Migrations: OK postgres=50 mysql=50`, `Contract Sync: OK`, `Go .Table( Scan: OK`)
  - `cd backends/go && go vet ./... && go test -count=1 ./...`: all packages passed (including `TestRoutesMatchContract`, `TestMigrationsParity`, `internal/pkg/notify`)
  - Embedded PG integration tests (`RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/`): 30/30 passed (`TestNotifyModule`, `TestNotifyMultiTenantScopingAndCloudSMS`, `TestMultiTenantNewModulesIsolation`, `TestRegisterAndResetPassword`, etc.)
  - `cd web && pnpm gen:api && pnpm build && pnpm lint && pnpm test`: all passed (21 test files / 98 tests green; advisory `pnpm knip` zero dead exports in modified files)
