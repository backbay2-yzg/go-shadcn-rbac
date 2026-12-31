# Demo Protection Mode & Free Cloud Deployment (Cloudflare Pages + Railway/Render + Neon)

- **Tier**: M
- **Status**: Archived
- **Created**: 2026-12-31
- **Affected Layers**: `contracts` / `backends/go` / `web` / `deploy` / `.github/workflows` / `docs`

## 1. Goal & Non-Goals

- **Goal**:
  1. Add a config-driven **Demo Protection Mode** (`app.demoMode` / `APP_DEMO_MODE=true`) that blocks destructive/mutating endpoints with a dedicated `40305` error code while preserving sign-in, token refresh, logout, lock-screen password check, MFA login verification, and tenant impersonation preview, and disables periodic DB-polling background jobs so free-tier Railway/Render + Neon instances cleanly scale to zero.
  2. Enhance the frontend sign-in experience with **backend cold-start warmup & status feedback**, configurable request timeout (`VITE_API_TIMEOUT_MS`), demo account hint + one-click fill button, and an authenticated demo-mode banner (both `zh-CN` and `en-US`).
  3. Ship turnkey free-tier deployment configurations for **Cloudflare Pages** (`web/public/_redirects`, `_headers`), **Render** (`render.yaml`), **Railway** (`railway.toml`), **Neon PostgreSQL** (`PORT` & `DATABASE_URL` env fallbacks + generous cold-start DB ping timeout), a guarded GitHub Actions workflow (`.github/workflows/deploy-demo.yml`), and a step-by-step guide (`docs/deploy-demo.md`).
- **Non-Goals**:
  - No database schema or migration changes (`db/migrations/` untouched).
  - No actual cloud account provisioning or secret creation on external providers (documented step-by-step for the repository owner).

## 2. Impact Matrix

- **Contract (`contracts/openapi.yaml`)**:
  - `x-error-codes`: register `40305: 演示模式已开启，禁止修改或删除数据`.
  - `components.schemas.PublicConfig`: add boolean property `demoMode` (`是否处于演示保护模式`).
- **Database (`db/migrations/{postgres,mysql}/`)**:
  - None.
- **Go Backend (`backends/go/`)**:
  - `internal/config/config.go` & `config_test.go`: add `AppConfig.DemoMode` (`APP_DEMO_MODE`), `Config.IsDemo()`, `PORT` fallback (when `APP_SERVER_ADDR` unset), and `DATABASE_URL` fallback (when `APP_DATABASE_DSN` unset).
  - `internal/infra/db/db.go`: increase initial `PingContext` timeout from 5s to 15s for Neon serverless cold starts.
  - `internal/pkg/errs/errs.go` & `internal/pkg/i18n/i18n.go`: add `errs.ErrDemoMode` (`403` / `40305`) and English translation.
  - `internal/middleware/middleware.go` & `middleware_test.go`: add `DemoGuard(a, method, operationID)` with explicit auth/preview allowlist.
  - `internal/router/router.go`: wire `DemoGuard` on non-GET routes (after `MFAGuard` on protected routes and after `Feature` on public non-GET routes).
  - `internal/module/public/service.go`: expose `DemoMode` in `PublicConfig`.
  - `internal/module/job/job.go`: skip background 30s DB-polling scheduler when `cfg.IsDemo()` so idle cloud instances & Neon scale to zero.
  - `test/integration/`: add end-to-end integration test covering Demo Mode (`public/config` flag, `login`/`logout`/`verifyPassword`/`impersonateTenant` allowed, protected & public mutations blocked with `403` / `40305`, bilingual error message).
- **Web Frontend (`web/`)**:
  - `src/api/schema.d.ts`: regenerate via `pnpm gen:api`.
  - `src/api/client.ts`: add `ErrorCode.DemoMode = 40305`, `API_TIMEOUT_MS` (`VITE_API_TIMEOUT_MS`, default `20_000`), and per-request `timeout` option.
  - `src/main.tsx`: support `queryMeta: { silent?: boolean }` in `QueryCache.onError` so cold-start warmup retries do not spam error toasts.
  - `src/hooks/use-public-config.ts`: support optional `{ silent?: boolean; coldStartRetry?: boolean }` options for sign-in warmup.
  - `src/features/auth/sign-in/`: add `useBackendWarmup` / warmup indicator (waking + elapsed seconds, ready confirmation, error + retry button), demo account card with one-click fill (respecting `publicConfig?.demoMode` or `VITE_DEMO_MODE`, plus optional `VITE_DEMO_USERNAME`/`VITE_DEMO_PASSWORD`/`VITE_DEMO_TENANT_CODE`).
  - `src/components/layout/authenticated-layout.tsx`: add compact `DemoModeBanner` when `publicConfig?.demoMode` is true.
  - `src/i18n/locales/{zh-CN,en-US}.ts`: add bilingual copy for demo mode & cold-start warmup.
  - `public/_redirects` & `public/_headers`: Cloudflare Pages SPA fallback & security/cache headers.
  - Vitest browser tests covering warmup states, retry, demo account fill, and authenticated demo banner.
- **Deployment, CI & Docs**:
  - `render.yaml`, `railway.toml`, `.github/workflows/deploy-demo.yml`, `docs/deploy-demo.md`, `README.md`, `docs/specs/core-rbac.md`.

## 3. Execution Checklist

- [x] Update `contracts/openapi.yaml` (`x-error-codes` `40305`, `PublicConfig.demoMode`)
- [x] Implement Go config (`APP_DEMO_MODE`, `PORT`, `DATABASE_URL`), `ErrDemoMode` + i18n, `DemoGuard` middleware, router wiring, `PublicConfig.DemoMode`, job scheduler demo skip, DB ping timeout, and unit + embedded-PG integration tests
- [x] Run `pnpm gen:api`, update frontend API client, silent query meta, sign-in warmup & demo card, authenticated demo banner, i18n, Cloudflare Pages `_redirects`/`_headers`, and Vitest browser tests
- [x] Add `render.yaml`, `railway.toml`, `.github/workflows/deploy-demo.yml`, `docs/deploy-demo.md`, and update `README.md` + `docs/specs/core-rbac.md`
- [x] Pass full M-tier `rbac-verify` gate (`preflight.mjs --strict`, Go `vet`/`-race`/unit/embedded-PG integration tests, Web `gen:api`/`build`/`lint`/`format:check`/`test`, workflow & config validation)
- [x] Archive change directory to `docs/changes/archive/2026-12-31-demo-deploy-and-protection/`

## 4. Verification Evidence

- `preflight.mjs --strict`: `[CLEAN]` (migrations 52/52, 101 permission IDs, OpenAPI & `schema.d.ts` synced, 0 active unarchived changes, 0 `.Table(` hits).
- Backend tests:
  - `go vet ./...` — passed
  - `go test -race -count=1 ./internal/...` — all packages passed (including `TestRoutesMatchContract`, `TestMigrationsParity`, `TestConfigDemoModeAndCloudEnvFallbacks`, `TestDemoGuardMiddleware`)
  - `RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/` — all 34/34 integration tests passed (`PASS ok rbac/server/test/integration`), including `TestDemoProtectionMode`
- Codegen tests: `RBAC_CODEGEN_GO_TEST=1 node --test tools/codegen/*.test.mjs` — 12/12 passed.
- Frontend checks:
  - `pnpm gen:api && pnpm build` (standard + Cloudflare Pages demo env build, verified `dist/_redirects` & `dist/_headers`) — passed
  - `pnpm lint` — 0 errors / 0 warnings
  - `pnpm format:check` — passed
  - `pnpm knip` — 0 unused exports in newly added files
  - `pnpm test` (Vitest Headless Chromium) — 23/23 test files, 128/128 tests passed (including `demo-warmup.test.tsx`, `client.test.ts` 40305 test, and `lock-screen.test.tsx` `DemoModeBanner` test).
- Deployment configs: `railway.toml` validated via Python `tomllib`; `render.yaml`, `.github/workflows/deploy-demo.yml`, `.github/workflows/ci.yml`, `contracts/openapi.yaml` validated via `gopkg.in/yaml.v3`.
