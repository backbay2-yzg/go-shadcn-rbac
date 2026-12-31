---
name: rbac-derive-project
description: >-
  Guides deriving a new business project by cloning and rebranding this RBAC starter
  repository, or adding a non-Go backend implementation under backends/<lang>/
  (such as Java, Python, or Node.js) against contracts/openapi.yaml and db/migrations/.
  Use when bootstrapping a derived repository, renaming hardcoded rbac identifiers,
  or building/porting an alternative backend implementation.
---

# Project Derivation & Multi-Backend Onboarding (`rbac-derive-project`)

This repository is engineered both as a continuously evolving RBAC base and as a contract-first starter for derived business systems or alternative backend stacks. Identify which scenario applies and execute its checklist in [derive-checklist.md](./references/derive-checklist.md).

---

## Scenario A: Cloning & Rebranding into a New Business Project

Use Scenario A when initializing a new product repository cloned from this RBAC base.

### Step 1: Collect Target Project Decisions
Confirm these 5 parameters with the user before making bulk edits:
1. **Project slug & display brand**: e.g., slug `erp` (lowercase, used for DB name, Redis prefix, storage keys, package names) and display name `"ERP Admin"`.
2. **Go module path**: e.g., `github.com/acme/erp/server` or `erp/server` (replacing `rbac/server`).
3. **Multi-tenancy mode**: Default `tenant.enabled: false` (single-tenant on default tenant `1`, zero code removal needed) or `tenant.enabled: true` + `baseDomain`. **Do not rip out `TenantScoped`** so multi-tenancy remains toggleable via config.
4. **Primary database**: PostgreSQL 15+ (default) or MySQL 8.0+ (keep paired migrations in `db/migrations/{postgres,mysql}/` unless the team explicitly drops dual-DB support).
5. **Ports & production secrets**: Host ports (defaults `:8080` API, `:3000` Web) and fresh `JWT_SECRET` (>= 32 chars) + admin seed password if going straight to staging/prod.

### Step 2: Rebrand Go Backend & Align Toolchain Versions
Work through Section 1 of [derive-checklist.md](./references/derive-checklist.md):
1. Update `backends/go/go.mod` (`module <new-module>`) and bulk-replace `"rbac/server/internal/...` imports across `backends/go/{cmd,internal,test}/`.
2. **Keep Go versions aligned**: `backends/go/go.mod` (`go 1.26.0`), `deploy/Dockerfile.go` (`FROM golang:1.26-alpine`), and `.github/workflows/ci.yml` (`go-version-file: backends/go/go.mod`) are aligned on Go `1.26` — keep `Dockerfile.go` in sync whenever bumping `go.mod` (`golang:*-alpine` sets `GOTOOLCHAIN=local`).
3. Update `backends/go/config.yaml`, `internal/config/config.go` (`App.Name`, `JWT.Issuer`), `internal/infra/cache/cache.go` (Redis prefix `"<slug>:"`), `cmd/devpg/main.go` (`~/.<slug>-dev-pg` and DB name), and `test/integration/setup_test.go` (`<slug>_test`).
4. **Preserve reserved RBAC invariants**: Keep built-in role codes (`super_admin`, `tenant_admin`) and `reservedTenantCodes` (`platform`, `www`, `api`, `admin`, `app`, `static`) intact unless all migrations, Go constants, and frontend checks are refactored together.

### Step 3: Rebrand Web Frontend & Browser Storage Keys
Work through Section 2 of [derive-checklist.md](./references/derive-checklist.md):
1. Update `web/package.json` (`"name"`), `web/index.html` (`<title>`, meta description), and `web/public/images/favicon*`.
2. Update fallback brand strings (`'RBAC Admin'`) in `app-sidebar.tsx` and `auth-layout.tsx`, and update localized brand/welcome strings (`common.appName`, `dashboard.welcome`: `'欢迎使用 RBAC 管理系统'` / `'Welcome to RBAC Admin System'`) in `web/src/i18n/locales/{zh-CN,en-US}.ts`.
3. Namespace **all** `rbac.*` browser storage keys so local development on `localhost` never collides across derived projects:
   - `localStorage`: `rbac.accessToken`, `rbac.refreshToken`, `rbac.lastTenantCode`, `rbac.sessionIdentity` (`web/src/lib/token.ts`), `rbac.locale` (`web/src/i18n/index.ts`), `rbac.uiPrefs` (`web/src/stores/ui-prefs-store.ts`).
   - `sessionStorage`: `rbac.tabs` (`web/src/stores/tabs-store.ts`), `rbac.impersonate.returnTokens`, `rbac.oauth.redirect`, `rbac.oauth.provider`, `rbac.oauth.mode` (`web/src/lib/session.ts`).

### Step 4: Update Contract, Seed Data, Deploy & CI
Work through Section 3 of [derive-checklist.md](./references/derive-checklist.md):
1. Update `info.title` in `contracts/openapi.yaml`.
2. Review `db/migrations/{postgres,mysql}/000002_seed_data.up.sql` (platform tenant name, optional fresh admin bcrypt hash). Keep base `sys_permission` IDs `1000..9999` reserved for core RBAC; allocate all new derived business modules starting at `10000+`.
3. Update database credentials/names in `deploy/docker-compose.yml`, `deploy/docker-compose.mysql.yml`, and `.github/workflows/ci.yml`.

### Step 5: Reset Iteration History & Run Full Verification
1. Clean `docs/changes/`: remove old base entries inside `docs/changes/archive/` (keep `docs/changes/archive/.gitkeep` and `docs/changes/README.md`).
2. Keep `docs/specs/README.md`, `docs/specs/core-rbac.md`, `AGENTS.md`, `CLAUDE.md`, `db/AGENTS.md`, `backends/go/AGENTS.md`, `web/AGENTS.md`, and `.agents/` intact so the derived project inherits the full iteration & verification workflow from day one.
3. Activate [rbac-verify](../rbac-verify/SKILL.md) and pass the full L-tier verification gate (`preflight.mjs --strict`, Go `vet` + unit + embedded PG integration tests, Web `gen:api` + `build` + `lint`).

---

## Scenario B: Adding a Non-Go Backend (`backends/<lang>/`)

Use Scenario B when adding or replacing the backend with Java (Spring Boot), Python (FastAPI), Node.js (NestJS/Fastify), Rust, etc., while sharing the contract, database migrations, and React frontend.

### Step 1: Respect Shared Single-Source Assets
- Place the new implementation in `backends/<lang>/`.
- **Never duplicate or fork** `contracts/openapi.yaml`, `db/migrations/{postgres,mysql}/`, or `web/`.
- Point `backends/<lang>/` migration runner (Flyway / Liquibase / Alembic / custom runner or existing SQL files) at `db/migrations/{postgres,mysql}/` or execute those exact numbered `.up.sql` scripts so schema, soft-delete columns (`deleted_at BIGINT`), and `1000..9999` base seeds remain identical.

### Step 2: Implement Exact Protocol & Subtle Behavioral Contracts
Implement all 161 operations in `contracts/openapi.yaml` and verify **every behavioral requirement** in Section 4 of [derive-checklist.md](./references/derive-checklist.md), paying special attention to traps that break `web/` if subtly wrong:
- **Envelope & Serialization**: `{ code, message, data, requestId, errors? }` (`code = 0` on success; 5-digit `HHHNN` matching HTTP status `HHH`), string Snowflake IDs, UTC ISO 8601 timestamps, camelCase JSON, non-null `[]` arrays, `{ items, total, page, pageSize }` pagination.
- **Frontend Auth Interceptor Contract (`40100` vs `40101` vs `40102`)**:
  - `40101` -> Expired access JWT **only** (`web/src/api/client.ts` intercepts `40101` to trigger silent `POST /api/v1/auth/refresh` and retry).
  - `40100` -> Missing or malformed/invalid token (redirects to login without refresh).
  - `40102` -> Revoked/expired `sys_user_session` or refresh-token hash mismatch/reuse (immediately clears tokens and logs out).
- **Feature Gate & JSON `40400`**: Disabled or unknown `x-feature` routes (fail-closed, e.g. `/tenant/*` when `tenant.enabled=false`, `devtools` outside `app.env=dev`) and unknown `/api/*` paths must return HTTP `404` with JSON `{ code: 40400, ... }` envelope (never HTML 404). `GET /public/config` must return `features: string[]` listing enabled feature keys (sorted, non-null `[]`).
- **`GET /auth/me` & `GET /auth/menus`**:
  - Platform tenant (`id == 1`) `super_admin` receives `isSuperAdmin: true` and `permissions: ["*"]`; other users receive `enabled_role_perms ∩ tenant_package_perms` filtered by `platformOnly` and active `feature`.
  - `GET /auth/menus` excludes `type == 'button'` and **auto-completes ancestor `dir` nodes** for every authorized child `menu`/`link`.
- **Anti-Enumeration, DataScope & Tenancy**:
  - `GET /public/tenant/resolve` returns `{ matched: false, source: "disabled" }` when multi-tenancy is off, and `{ matched: false, source: "none" }` across `?host=` and `?code=` resolution for missing/reserved/disabled/expired tenants without leaking existence.
  - Automatic `tenant_id` scoping from JWT only (default tenant `1` when `tenant.enabled=false`), plus 5-level `DataScope` (`all`, `dept_and_child`, `dept`, `self`, `custom`) on both list and single-record queries.

### Step 3: Build Contract Parity & Integration Suites
1. Add an automated contract test in `backends/<lang>/` (mirroring `backends/go/internal/router/contract_test.go`) that parses `../../contracts/openapi.yaml` and asserts 1:1 parity across `Method + Path`, `operationId`, public `security: []`, `x-permission`, `x-feature`, and `x-audit`. If the backend intentionally omits optional `x-feature` modules, list them in `unsupportedFeatures` to skip route-registration checks for those operations while still returning HTTP `404` / `40400` at runtime.
2. Port the end-to-end scenarios from `backends/go/test/integration/api_test.go` (`TestSingleTenant` and `TestMultiTenant`) against `backends/<lang>/`.

### Step 4: Author `backends/<lang>/AGENTS.md` & Wire Deploy / CI
1. Create `backends/<lang>/AGENTS.md` (< 8,000 UTF-8 bytes) documenting directory layout, ORM tenant-isolation mechanism, DataScope helper usage, cache invalidation hooks, and build/test commands; link it from root `AGENTS.md` (and `CLAUDE.md`).
2. Add `deploy/Dockerfile.<lang>`, update `deploy/nginx.conf` (`proxy_pass http://backend:<port>;`) and `deploy/docker-compose*.yml` / `.github/workflows/ci.yml`, and verify the unmodified `web/` frontend (`cd web && pnpm gen:api && pnpm build && pnpm lint`) works seamlessly against the new backend.
