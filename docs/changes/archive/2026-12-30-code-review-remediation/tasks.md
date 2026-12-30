# Tasks: 未提交代码全量审查问题闭环整改

> Cross-session rule: Check off `[x]` immediately after verifying each phase. When resuming in a new session, start at the first `[ ]` item.

## Phase 1: Contract, Paired Migrations, Repo Config & Deploy/CI (`rbac-contract-migration`)
- [x] Delete leaked upload artifact `backends/go/uploads/` and configure `.gitignore`, `.dockerignore`, `.gitattributes`
- [x] Update `contracts/openapi.yaml` (`40304`, optional `mfaSetupRequired`, schema bounds, `importUsers.deptId`, path-item `IdPath` hoisting)
- [x] Apply paired PostgreSQL & MySQL in-place fixes across `000005`/`000008`/`000010`/`000017`/`000019`/`000021`/`000025`/`000026`
- [x] Update deploy & CI configs (`deploy/nginx.conf`, `deploy/docker-compose.yml`, `deploy/docker-compose.mysql.yml`, `.github/workflows/ci.yml`)
- [x] Verify preflight (migration pairing 52/52 & `sys_permission`) and `cd backends/go && go test -count=1 ./internal/infra/db/...`

## Phase 2: Go Core Infrastructure, Security, Tenancy & Shared Services
- [x] Harden `internal/config`, `internal/pkg/ctxkit`, `internal/infra/db/{db,migrate,tenant_plugin}.go`, and `internal/model/models.go` (`UserSession.Impersonated`, `IDField`, `json:"-"`)
- [x] Harden security & utility packages (`errs`, `resp`, `netguard`, `notify`, `storage/s3`, `oauth`, `captcha`, `totp`, `security`, `types`, `validate`, `csvx`, `httpx`, `tree`, `i18n`)
- [x] Harden `internal/infra/cache`, `internal/service/{perm,session,tenantsvc,configsvc,sse,apilog}`, `internal/middleware/*`, `internal/app`, `internal/router`, and `cmd/server/main.go`
- [x] Pass `cd backends/go && go vet ./... && go test -count=1 ./internal/router/... ./internal/pkg/... ./internal/infra/... ./internal/service/... ./internal/middleware/...`

## Phase 3: Go Business Modules Security & Logic Fixes (`internal/module/**`)
- [x] Harden `role` (anti-escalation, subset checks, `GuardTargetUsers`) and `user` (read-only sensitive mask protection, tenant-unique email/phone, quota lock, `deptId` import)
- [x] Harden `auth` (MFA token hashing, per-user rate limit, impersonation exemption/guards, self-service anti-enumeration) and `social` (state hash, intent/binding checks, disabled account guard)
- [x] Harden `file` & `notice` (streaming upload, ticket hashing, attachment `DataScope`, unified `40400`)
- [x] Harden `monitor`, `message`, `notify`, `sysconfig`, `tenant`, `job`, `dept`, `permission`, `public`
- [x] Pass `cd backends/go && go vet ./... && go test -race -count=1 ./...`

## Phase 4: Codegen Engine, Templates & Dev Middleware (`tools/codegen/*`)
- [x] Harden `dev-middleware.mjs` (Host/CSRF checks, prefix boundaries, execution mutex)
- [x] Harden `meta.mjs`, `spec.mjs`, `engine.mjs` (conflict scans, `10000+` permission block allocation, non-overwrite plan)
- [x] Fix `templates.mjs` escaping, field validation, date filtering, `httpx` usage, and scoped tree checks
- [x] Extract `tools/codegen/test-helpers.mjs` and pass `node --test tools/codegen/*.test.mjs` (with `RBAC_CODEGEN_GO_TEST=1`)

## Phase 5: Frontend API Sync, Core Guards, Pro Components & Business Pages (`web/`)
- [x] Run `pnpm gen:api`, update `src/api/{client,index,types}.ts` (`ErrorCode.MFASetupRequired = 40304`, refresh safety, `importUsers` `deptId`)
- [x] Fix cross-tab lockscreen isolation, persistent `<InboxSSEStream />`, and `mustChangePwd || mfaSetupRequired` route/query guards
- [x] Extract shared utilities (`download.ts`, `simple-markdown.tsx`, `session.ts`, `format.ts` timezone alignment) and fix Pro components
- [x] Fix business feature pages (`users`, `tenants`, `roles`, `auth`, `devtools`, `notify`, `configs`, `notices`, `menus`, `storage`, `depts`, `dashboard`, `tabs`)
- [x] Run `pnpm format`, `pnpm build`, `pnpm lint`, `pnpm format:check`, and `pnpm test`

## Phase 6: Integration Regression Tests, Living Specs & L-Tier Verification Archive (`rbac-verify`)
- [x] Add & update embedded PostgreSQL integration regression tests in `backends/go/test/integration/` and pass `RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/`
- [x] Sync living specs (`docs/specs/*.md`), `docs/decisions.md`, directory `AGENTS.md`, and `.agents/skills/*`
- [x] Pass full L-tier verification gate (`preflight.mjs --strict`, Codegen tests, Go `vet`/`-race`/embedded PG integration, Web `gen:api`/`build`/`lint`/`format:check`/`test`)
- [x] Record final verification evidence below and move this directory to `docs/changes/archive/2026-12-30-code-review-remediation/`

## Session Handoff & Verification Log

- **Last Updated**: 2026-12-30 (Archived)
- **Notes / Decisions**:
  - Phase 1 (contract, paired migrations, repo config, deploy/CI) completed by `contract-db-author` (`#14`).
  - Phase 2 (Go core infra, security packages, multi-tenant plugin, shared services, middleware, models, app & router) completed by `go-core-author` (`#17`).
  - Phase 3 (ALL Go business modules + graceful job shutdown in `cmd/server/main.go`) & Phase 6 integration tests completed by `go-modules-author` (`#22`).
  - Phase 4 (Codegen engine, templates, spec/meta validation & dev middleware) completed by `codegen-author` (`#16`).
  - Phase 5 (frontend `schema.d.ts`, API client, cross-tab lock-screen, always-mounted SSE, forced MFA guard, Pro components, feature pages & LF formatting) completed by `web-author` (`#18`).
  - Phase 6 documentation/rules/skills sync (`db/AGENTS.md`, `backends/go/AGENTS.md`, `web/AGENTS.md`, `docs/decisions.md`, `docs/specs/{core-rbac,mfa,notice,notify,job}.md`, `.agents/skills/**`) completed by `docs-author` (`#21`).
  - Final L-tier verification gate & archive completed by `release-manager`.

### Final L-Tier Verification Summary

| Gate / Suite | Command | Result | Source / Details |
| :--- | :--- | :--- | :--- |
| Static Preflight | `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict` | **PASS** (exit 0) | `[CLEAN]`, PG/MySQL migrations `52/52` (`next=000027`), `sys_permission` `101` seeds, Go `.Table(` `0`, `schema.d.ts` synced, `0` active unarchived changes |
| Codegen Engine & Dev Middleware | `RBAC_CODEGEN_GO_TEST=1 node --test tools/codegen/engine.test.mjs tools/codegen/dev-middleware.test.mjs` | **PASS** (exit 0) | `12/12` passed (`0` failed, `0` skipped; includes isolated Go `vet` & contract tests for `single`, `tree`, `richTyped`) |
| Go Vet & Unit / Contract Tests | `cd backends/go && go vet ./... && go test -count=1 ./...` | **PASS** (exit 0) | All Go packages vet & unit/contract/migration-parity tests passed |
| Go Race Detector | `cd backends/go && go test -race -count=1 ./internal/...` | **PASS** (exit 0) | `0` data races across all `internal/...` packages (`#17`, `#22`) |
| Go Embedded PG Integration | `cd backends/go && RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/` | **PASS** (exit 0) | **35/35** end-to-end integration tests passed (`ok rbac/server/test/integration 47.502s`, `#22`) |
| Web OpenAPI Sync & Build | `cd web && pnpm gen:api && pnpm build` | **PASS** (exit 0) | `schema.d.ts` synced (`#18`); `tsr generate && tsc -b && vite build` succeeded in `692ms` (`0` TS errors) |
| Web Lint & Format Check | `cd web && pnpm lint && pnpm format:check` | **PASS** (exit 0) | ESLint `0` errors/warnings; Prettier LF style check passed across all matched files |
| Web Browser Tests | `cd web && pnpm test` | **PASS** (exit 0) | **22/22** test files, **117/117** tests passed in headless Chromium (`6.47s`; locale parity `1065/1065` per `#18`) |
