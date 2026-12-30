# Tasks: 0.2 i18n 基础设施

> Cross-session rule: Check off `[x]` immediately after verifying each phase. When resuming in a new session, start at the first `[ ]` item.

## Phase 1: Contract & Paired Migrations (`rbac-contract-migration`)
- [x] Run `preflight.mjs` & install `i18next` + `react-i18next`
- [x] Update `contracts/openapi.yaml` (`PublicConfig`, `MenuItem`, `Permission*`, `DictData*`, `DictOption`, `UserProfile`, `UpdateProfileRequest`, `User*`)
- [x] Create paired `db/migrations/{postgres,mysql}/000003_add_i18n.{up,down}.sql` with `i18n_key` / `locale` / `timezone` columns & seed backfills
- [x] Verify migration parity (`cd backends/go && go test ./internal/infra/db/...`)

## Phase 2: Go Backend i18n & Integration Tests
- [x] Implement `internal/pkg/i18n` (Accept-Language parser, `zh-CN`/`en-US` message & validation translators) + unit tests
- [x] Add `ctxkit.Locale` + `middleware.Locale()` + `resp.Fail` localization + `validate` localized messages & international `phone`/`locale` validators
- [x] Update Go models (`Permission`, `DictData`, `User`) and modules (`public`, `auth`, `permission`, `dict`, `user`, `dept`, `tenant`)
- [x] Pass `go vet ./... && go test -count=1 ./...` and add embedded PG integration tests for i18n (`Accept-Language: en-US`, `i18nKey`, `locale`/`timezone`, international `phone`)

## Phase 3: Web i18n Core & Localization
- [x] Run `cd web && pnpm gen:api` and update `web/src/api/client.ts` (`Accept-Language` header & localized network errors)
- [x] Build `web/src/i18n/{index,locales/zh-CN,locales/en-US}.ts`, `LanguageSwitch` component, and locale-aware `web/src/lib/format.ts`
- [x] Update `auth-store.ts`, `tabs-bar.tsx`, `menu-utils.ts`, `authenticated-layout.tsx`, `command-menu.tsx`, `pro/*`, and all feature pages (`auth`, `dashboard`, `profile`, `system/*`, `monitor/*`, `tenant/*`, `errors/*`)
- [x] Fix `search-provider.test.tsx` and add `i18n` unit/browser tests

## Phase 4: Full L-Tier Verification (`rbac-verify`)
- [x] Pass `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`
- [x] Pass Go `go vet ./...`, unit tests, and embedded PostgreSQL integration tests (`./test/integration/`)
- [x] Pass Web `pnpm gen:api`, `pnpm build`, `pnpm lint`, `pnpm test` (100% pass!), and `pnpm knip` advisory check

## Phase 5: Living Spec Sync & Archive
- [x] Create `docs/specs/i18n.md`, update `docs/specs/core-rbac.md` & `web/AGENTS.md` / `backends/go/AGENTS.md`
- [x] Update roadmap `proposal.md` checklist & move this directory to `docs/changes/archive/`

## Session Handoff & Verification Log

- **Last Updated**: 2026-12-30
- **Notes / Decisions**: Delivered full `zh-CN` + `en-US` infrastructure (D17); fixed pre-existing `search-provider.test.tsx` to test RBAC `CommandMenu` cleanly.
- **Verification Output**:
  - `preflight.mjs --strict`: PASS (exit 0, `next=000004`, `sys_permission=41`, Contract Sync OK, `.Table(` 0/44)
  - Go: `go vet ./... && go test -count=1 ./...` PASS; `RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/` PASS (`TestSingleTenant`, `TestMultiTenant`, `TestFeatureFlags`, `TestI18n`)
  - Web: `pnpm gen:api && pnpm build && pnpm lint && pnpm test` PASS (14/14 test files, 72/72 tests passed)
