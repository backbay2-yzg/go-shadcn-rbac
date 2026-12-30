# Tasks: 1.1 参数配置 + 租户覆盖

## Phase 1: Contract & Paired Migrations
- [x] Update `contracts/openapi.yaml` (`PublicConfig.params` & `/system/configs*`)
- [x] Create paired `db/migrations/{postgres,mysql}/000004_add_sys_config.{up,down}.sql`

## Phase 2: Go Backend & Tests
- [x] Add `model.SysConfig` and `model.TenantConfig`
- [x] Implement `internal/service/configsvc` (typed getters, validation, versioned cache) + unit tests
- [x] Implement `internal/module/sysconfig` + wire `app`, `public`, `router`
- [x] Add integration tests in `backends/go/test/integration/api_test.go` (`TestSysConfig`)

## Phase 3: Web Frontend (zh-CN & en-US)
- [x] Run `pnpm gen:api`, update `src/api/{types,index}.ts` and `src/i18n/locales/{zh-CN,en-US}.ts`
- [x] Build `web/src/features/system/configs/` + route `web/src/routes/_authenticated/system/configs.tsx`

## Phase 4: Verification & Archive
- [x] Pass `preflight.mjs --strict`, Go vet/unit/embedded PG integration tests, Web build/lint/test
- [x] Create `docs/specs/sys-config.md`, archive directory, and check off 1.1 in roadmap
