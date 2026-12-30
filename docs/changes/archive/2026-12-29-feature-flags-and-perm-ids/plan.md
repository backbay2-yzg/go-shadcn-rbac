# 0.1 功能开关通用化与权限 ID 约定演进

- **Tier**: M
- **Status**: Archived <!-- Active | Verified | Archived -->
- **Created**: 2026-12-29
- **Affected Layers**: `contracts` / `backends/go` / `web` / `docs` / `.agents`
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.0 0.1) & `docs/decisions.md` (D11, D14)

## 1. Goal & Non-Goals

- **Goal**:
  1. 将功能开关能力从 `tenantsvc` 抽离为独立的 `featuresvc.Service`，支持通用 `features` 配置映射与环境变量覆盖，**未知开关默认关闭（fail-closed）**，`tenant` 仍以 `tenant.enabled` 为唯一真相，`devtools` 仅在 `app.env == "dev"` 且显式开启时生效。
  2. 在 `contracts/openapi.yaml` 的 `PublicConfig` 中增加 `features: string[]`（返回当前已开启开关列表），保持 `tenantEnabled` 向下兼容；前端同步类型并提供 `usePublicConfig` / `useFeature` Hook 与菜单表单功能开关选项。
  3. 路由契约测试 `TestRoutesMatchContract` 支持 `unsupportedFeatures`（允许裁剪/多语言后端显式跳过未实现的可选 `x-feature` 模块，但核心接口不可跳过，且已声明不实现的模块不得残留注册路由）。
  4. 将 `sys_permission` 基座保留号段由 `1000..3999` 扩展为 `1000..9999`（派生业务从 `10000+` 起），同步更新 `preflight.mjs`、各层 `AGENTS.md`、`.agents/skills/` 及 `docs/specs/core-rbac.md`，并在 `db/AGENTS.md` 明确新增基座权限须同步授权标准套餐 `package_id = 1`（已有自定义套餐不自动获得）。
- **Non-Goals**:
  - 不新增任何数据库迁移文件（现有 `000002_seed_data` 已占 `1000..3204`，保持不变）。
  - 不实现具体可选业务模块（如 `notice` / `job` / `devtools` 页面），仅奠定通用基础设施。
  - 不涉及国际化（留待 0.2）。

## 2. Impact Matrix

- **Contract (`contracts/openapi.yaml`)**:
  - Updated schema: `PublicConfig` 新增必选字段 `features: string[]`（`GET /public/config` / `getPublicConfig`）。
  - Updated description: `x-feature` 注明未知或未开启开关默认拒绝并返回 `40400`。
  - Error codes (`x-error-codes`): None。
- **Database (`db/migrations/{postgres,mysql}/`)**:
  - Migration version: None（仅更新 `db/AGENTS.md` 权限号段与套餐授权规范）。
- **Go Backend (`backends/go/`)**:
  - New package: `internal/service/featuresvc/{featuresvc.go,featuresvc_test.go}`。
  - Updated packages: `internal/config`（新增 `Features map[string]bool` 及 `APP_FEATURES` 环境变量覆盖）、`internal/app`、`internal/service/tenantsvc`（移除 `FeatureTenant`/`FeatureEnabled`）、`internal/service/perm`、`internal/middleware`、`internal/module/public`、`internal/router/contract_test.go`（抽离 `checkContractParity` 支持 `unsupportedFeatures` 并补充单测）、`cmd/server/main.go`、`config.yaml`。
  - Tests: `featuresvc` 单测、`config` 单测、`contract_test.go` `unsupportedFeatures` 单测、内嵌 PG 集成测试（`test/integration/api_test.go` 覆盖 `PublicConfig.features`、`devtools` 生产强制关闭、未知 `feature` 菜单过滤）。
- **Web Frontend (`web/`)**:
  - Files touched: `src/api/schema.d.ts`（`pnpm gen:api`）、`src/hooks/use-public-config.ts`（`usePublicConfig` / `useFeature`）、`src/hooks/use-public-config.test.tsx`、`src/components/layout/app-sidebar.tsx`、`src/features/auth/auth-layout.tsx`、`src/features/auth/sign-in/components/user-auth-form.tsx`、`src/features/system/menus/menu-form-dialog.tsx`。
- **Preflight, Skills & Living Docs**:
  - `.agents/skills/rbac-verify/scripts/preflight.mjs`（`10000+` 业务号段检测与推荐）
  - `AGENTS.md`, `db/AGENTS.md`, `backends/go/AGENTS.md`, `web/AGENTS.md`, `docs/specs/core-rbac.md`
  - `.agents/skills/{rbac-contract-migration,rbac-derive-project,rbac-iterate,rbac-new-module,rbac-verify}/**`

## 3. Execution Checklist

- [x] Update `contracts/openapi.yaml` (`PublicConfig.features` & `x-feature` fail-closed description)
- [x] Implement Go `featuresvc`, config `features`/`APP_FEATURES`, wire `app`/`middleware`/`perm`/`public`, and support `unsupportedFeatures` in `contract_test.go`
- [x] Add Go unit tests (`featuresvc`, `config`, `contract_test`) and embedded PG integration test assertions
- [x] Run `cd web && pnpm gen:api`, add `usePublicConfig`/`useFeature` hook, update callers & menu feature options
- [x] Update `preflight.mjs` (`10000+`), `AGENTS.md` files, `.agents/skills/**`, and `docs/specs/core-rbac.md`
- [x] Pass `rbac-verify` M-tier verification gate (including embedded PG integration tests & web tests)
- [x] Update roadmap `proposal.md` checklist & move this directory to `docs/changes/archive/`

## 4. Verification Evidence

- `preflight.mjs --strict`: PASS (exit 0; Migrations OK `next=000003`, `sys_permission` OK `Next 10000+ block: 10000`, Contract Sync OK, Go `.Table(` Scan OK `0/43`)
- Backend unit & contract tests: `cd backends/go && go vet ./... && go test -count=1 ./...` — PASS (`config`, `infra/db`, `router` incl. `TestRoutesMatchContract`/`TestContractParityUnsupportedFeatures`/`TestUnregisteredOptionalRouteReturns40400`, `service/featuresvc`)
- Backend embedded PG integration tests: `RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/` — PASS (`TestSingleTenant`, `TestMultiTenant`, `TestFeatureFlags`, 14.43s)
- Frontend `gen:api` / `build` / `lint` / `test` / `knip`: `pnpm gen:api` PASS; `pnpm build` (`tsr generate && tsc -b && vite build`) PASS; `pnpm lint` PASS; `pnpm exec vitest run --browser.headless src/hooks/use-public-config.test.tsx` PASS (3/3); `pnpm knip` 0 findings in modified/added files（全量 `pnpm test` 中原有 `src/context/search-provider.test.tsx` 因历史中文文案改造存在 7 处既有失败，与本次改动无关）
