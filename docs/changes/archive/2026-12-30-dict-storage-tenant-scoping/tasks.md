# Tasks: Tenant Scoping for Dict Management & Storage Configuration

> Cross-session rule: Check off `[x]` immediately after verifying each phase. When resuming in a new session, start at the first `[ ]` item.

## Phase 1: Contract & Paired Migrations (`rbac-contract-migration`)
- [x] Run `node .agents/skills/rbac-verify/scripts/preflight.mjs` to lock migration version (`000026`)
- [x] Update `contracts/openapi.yaml` (`overrideDictType`, `DictType`, `DictTypeSave`, `DictData`, `StorageConfig`, `StorageConfigSave`)
- [x] Create `db/migrations/postgres/000026_tenant_dict_and_storage.{up,down}.sql`
- [x] Create `db/migrations/mysql/000026_tenant_dict_and_storage.{up,down}.sql`
- [x] Verify migration parity (`cd backends/go && go test ./internal/infra/db/...`)

## Phase 2: Go Backend & Contract Parity
- [x] Move `DictType`, `DictData`, `StorageConfig` to tenant-scoped models in `backends/go/internal/model/models.go`
- [x] Implement tenant-scoped `dict` module (`OverrideType`, `builtin`/`overridable`, merged list & fallback `Options`) and register route in `internal/router/router.go`
- [x] Implement `storage.NormalizeKeyPrefix` + `Config.KeyPrefix` + unit tests in `internal/pkg/storage/`
- [x] Implement tenant-scoped storage management in `internal/module/file/{dto,service}.go` (tenant S3-only, `keyPrefix`, dual-source `driverByID`, sanitized fallback, revert-to-platform)
- [x] Pass `cd backends/go && go vet ./... && go test -count=1 ./...`
- [x] Add end-to-end integration tests for multi-tenant dict & BYOS storage in `backends/go/test/integration/`

## Phase 3: Web API & Pro Pages (`rbac-frontend-page`)
- [x] Run `cd web && pnpm gen:api` and add `overrideDictType` in `web/src/api/index.ts`
- [x] Update `web/src/hooks/use-dict.ts` to include `tenantId` in query key
- [x] Update `web/src/i18n/locales/{zh-CN,en-US}.ts`
- [x] Update `web/src/features/system/dicts/{index,dict-form-dialogs}.tsx`
- [x] Update `web/src/features/files/storage/{index,storage-form-dialog}.tsx`

## Phase 4: Full L-Tier Verification (`rbac-verify`)
- [x] Pass `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`
- [x] Pass Go `go vet ./...`, unit tests, and embedded PostgreSQL integration tests (`./test/integration/`)
- [x] Pass Web `pnpm build`, `pnpm lint`, `pnpm test`, and advisory `pnpm knip`

## Phase 5: Living Spec Sync & Archive
- [x] Create `docs/specs/dict.md` and update `docs/specs/file-storage.md`, `docs/specs/core-rbac.md`, `AGENTS.md`, `db/AGENTS.md`
- [x] Record verification outputs below and move change directory to `docs/changes/archive/`

## Session Handoff & Verification Log

- **Last Updated**: 2026-12-30
- **Notes / Decisions**: Dict management (`1500..1503`) granted to standard package `1`; Storage config (`4200..4203`) unlocked (`platform_only=FALSE`) without auto-grant to standard package `1` (enterprise opt-in); S3 `keyPrefix` validated and baked into `sys_file.object_key` on upload.
- **Verification Output**:
  - `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`: exit 0 (`Migrations: OK postgres=52 mysql=52`, `Contract Sync: OK`, `Go .Table( Scan: OK`)
  - `cd backends/go && go vet ./... && go test -count=1 ./...`: all packages passed (including `TestRoutesMatchContract`, `TestMigrationsParity`, `TestNormalizeKeyPrefix`)
  - Embedded PG integration tests (`RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/`): 32/32 passed (including `TestDictMultiTenantScoping`, `TestStorageMultiTenantBYOSAndKeyPrefix`, `TestFileStorage`, `TestMultiTenantNewModulesIsolation`)
  - `cd web && pnpm gen:api && pnpm build && pnpm lint && pnpm test`: all passed (21 test files / 101 tests green; advisory `pnpm knip` zero dead exports in modified files)
