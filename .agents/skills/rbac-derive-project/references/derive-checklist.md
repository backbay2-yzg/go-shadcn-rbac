# Project Derivation & Multi-Backend Checklist

Use `<slug>` (e.g., `erp`) for lowercase technical identifiers and `<Brand Name>` (e.g., `ERP Admin`) for user-facing titles.

---

## 1. Scenario A — Go Backend Rebranding Checklist (`backends/go/`)

| File / Path | Current Hardcoded Value(s) | Derivation Action |
| :--- | :--- | :--- |
| `backends/go/go.mod` | `module rbac/server` (`go 1.26.0`) | Rename module (e.g., `module <slug>/server` or `github.com/<org>/<slug>/server`). |
| `deploy/Dockerfile.go` & `.github/workflows/ci.yml` | `FROM golang:1.26-alpine` (`GOTOOLCHAIN=local`) & `ci.yml` `go-version-file: backends/go/go.mod` (`go 1.26.0`) | **Toolchain alignment**: Keep `deploy/Dockerfile.go` base image tag aligned whenever bumping `backends/go/go.mod`. |
| `backends/go/{cmd,internal,test}/**/*.go` | `"rbac/server/internal/..."` | Bulk-replace import prefix `"rbac/server/` with `"<new-module>/`. |
| `backends/go/config.yaml` & `backends/go/internal/config/config.go` | `app.name: "RBAC Admin"`, `jwt.issuer: "rbac-base"`, `dbname=rbac`, env prefix `APP_*` | Update `app.name` (`"<Brand Name>"`), `jwt.issuer` (`"<slug>"`), and DSN `dbname=<slug>`. Keep `APP_*` env override convention (or update `applyEnv` + `deploy/` + `ci.yml` together). |
| `backends/go/internal/infra/cache/cache.go` (`New`, line 64) | Redis key prefix `"rbac:"` | Change to `"<slug>:"` so shared Redis instances never collide. |
| `backends/go/cmd/devpg/main.go` | `~/.rbac-dev-pg`, database `rbac`, env `RBAC_PG_REPO` | Change local embedded PG data dir to `~/.<slug>-dev-pg` and DB name to `<slug>` (keep or rename `RBAC_PG_REPO` in docs/Makefile). |
| `backends/go/test/integration/setup_test.go` | DB `rbac_test`, port `54329`, temp dir `rbac-embedded-pg`, `RBAC_TEST_*` env vars | Update test DB name (`<slug>_test`) and temp runtime folder if running parallel CI runners; if keeping `rbac-verify` scripts unchanged, retain `RBAC_TEST_EMBEDDED_PG` / `RBAC_TEST_DRIVER` / `RBAC_TEST_DSN` / `RBAC_TEST_PG_REPO`. |
| `internal/model/base.go` & `internal/module/role/service.go` | Reserved role codes: `super_admin`, `tenant_admin` | **Keep unchanged** (coupled with `000002_seed_data`, permission calculation, and integration tests). |
| `internal/module/tenant/service.go` | `reservedTenantCodes`: `platform`, `www`, `api`, `admin`, `app`, `static` | **Keep existing set**; append project-specific reserved subdomains (e.g., `cdn`, `docs`, `ws`) if using subdomain tenant resolution. |

---

## 2. Scenario A — Web Frontend Rebranding Checklist (`web/`)

| File / Path | Current Hardcoded Value(s) | Derivation Action |
| :--- | :--- | :--- |
| `web/package.json` | `"name": "rbac-web"` | Change to `"<slug>-web"`. |
| `web/index.html` & `web/public/images/` | `<title>RBAC Admin</title>`, meta description, `public/images/favicon*` | Replace HTML title, meta description, and favicon assets. |
| `web/src/components/layout/app-sidebar.tsx` | Fallback brand `'RBAC Admin'` | Replace fallback string with `'<Brand Name>'` (runtime value comes from `GET /public/config` `appName` when loaded). |
| `web/src/features/auth/auth-layout.tsx` | Fallback brand `'RBAC Admin'` | Replace fallback string with `'<Brand Name>'`. |
| `web/src/i18n/locales/{zh-CN,en-US}.ts` | `common.appName` (`'RBAC Admin'`) & `dashboard.welcome` (`'欢迎使用 RBAC 管理系统'` / `'Welcome to RBAC Admin System'`) | Replace localized app name and dashboard welcome copy with new product branding (`dashboard/index.tsx` reads `t('dashboard.welcome')`). |
| `web/src/lib/token.ts` | `rbac.accessToken`, `rbac.refreshToken`, `rbac.lastTenantCode`, `rbac.sessionIdentity` | Rename `localStorage` keys to `<slug>.accessToken`, `<slug>.refreshToken`, `<slug>.lastTenantCode`, `<slug>.sessionIdentity`. |
| `web/src/stores/tabs-store.ts` | `rbac.tabs` | Rename persisted multi-tab `sessionStorage` key to `<slug>.tabs`. |
| `web/src/i18n/index.ts` | `rbac.locale` | Rename persisted locale `localStorage` key to `<slug>.locale`. |
| `web/src/stores/ui-prefs-store.ts` | `rbac.uiPrefs` | Rename persisted UI preferences / lock-screen `localStorage` key to `<slug>.uiPrefs`. |
| `web/src/lib/session.ts` | `rbac.impersonate.returnTokens`, `rbac.oauth.redirect`, `rbac.oauth.provider`, `rbac.oauth.mode` | Rename `sessionStorage` keys to `<slug>.impersonate.returnTokens`, `<slug>.oauth.redirect`, `<slug>.oauth.provider`, `<slug>.oauth.mode`. |

---

## 3. Scenario A — Contract, Seeds, Deploy, CI & Docs Reset

| File / Path | Current Hardcoded Value(s) | Derivation Action |
| :--- | :--- | :--- |
| `contracts/openapi.yaml` | `info.title` | Update API specification title to `<Brand Name> API` and run `cd web && pnpm gen:api`. |
| `db/migrations/{postgres,mysql}/000002_seed_data.up.sql` | Platform tenant `1` (`code='platform'`), standard package `1`, `admin` / `admin123` bcrypt hash, initial base permission IDs `1000..3204` (`1000..9999` base reserved) | Update platform tenant display name or initial admin bcrypt hash in **both** `postgres` and `mysql` seeds if required. Keep `1000..9999` reserved for base RBAC; start all derived business permissions at `10000+`. |
| `deploy/docker-compose.yml` & `deploy/docker-compose.mysql.yml` | `POSTGRES_USER/DB: rbac`, `MYSQL_DATABASE/USER: rbac`, `rbac_password`, ports `3000:80` & `8080:8080` | Update database name/user/password placeholders (`<slug>`), host ports if needed, and production `JWT_SECRET`. |
| `deploy/nginx.conf` | `proxy_pass http://backend:8080;` | Keep `http://backend:8080` unless backend container port changes. |
| `README.md` | `# RBAC 管理系统基座`, `~/.rbac-dev-pg`, `rbac` / `rbac_test` | Rebrand project title/intro, local embedded PG folder `~/.<slug>-dev-pg`, and example DB names (`<slug>` / `<slug>_test`). |
| `.github/workflows/ci.yml` | `POSTGRES_USER: rbac`, `rbac_password`, `rbac_test`, `go-version-file: backends/go/go.mod` | Update test DB names/credentials (`<slug>_test`) if changed; keep `go-version-file` pointing at `backends/go/go.mod`. |
| `docs/changes/` & `docs/specs/` | Base archived changes (if any) & `docs/specs/core-rbac.md` | Empty `docs/changes/archive/*` (keep `.gitkeep` and `docs/changes/README.md`); keep `docs/specs/core-rbac.md` as the RBAC baseline specification. |

---

## 4. Scenario B — Multi-Language Backend (`backends/<lang>/`) Behavioral Parity Checklist

Every replacement or parallel backend (`backends/java/`, `backends/python/`, `backends/node/`, etc.) **must** satisfy all items below so the shared `web/` frontend and contract tests work without a single frontend change.

### A. Envelope, IDs, Time & Pagination
- [ ] **Unified JSON Envelope**: Every response (including `401`, `403`, `404`, `429`, `500`) returns `{ code, message, data, requestId, errors? }` with `Content-Type: application/json`.
  - Success: HTTP `200`, `code: 0` (`create*` endpoints return `data: { "id": "<snowflake-string>" }` with HTTP `200` and `code: 0`).
  - Failure: 5-digit `HHHNN` where `Math.floor(code / 100) === httpStatus`.
  - Request ID: Read incoming `X-Request-Id` (or generate UUID/Snowflake), echo in `X-Request-Id` response header and `requestId` JSON field.
- [ ] **Validation `40000` Field Mapping**: Request body/query/path validation failures return HTTP `400`, `code: 40000`, and `errors: [{ "field": "<camelCaseJsonOrFormName>", "message": "..." }]` so frontend `handleServerError(e, form)` binds errors directly to form inputs.
- [ ] **String Snowflake IDs & UTC Timestamps**: All 64-bit Snowflake IDs serialize as JSON `string`; all timestamps are stored and serialized in UTC ISO 8601 (`YYYY-MM-DDTHH:mm:ssZ` or millisecond precision); empty collections serialize as `[]` (never `null`).
- [ ] **Pagination Normalization**: Query params `page` (default `1`, `<1` -> `1`) and `pageSize` (default `20`, `<1` -> `20`, `>200` -> `200`); response `data` is `{ items: [...], total, page, pageSize }`.

### B. Exact `401xx` / `403xx` / `40400` Semantics (Frontend Interceptor Contract)
- [ ] **`40101` vs `40100` vs `40102` (Critical!)**:
  - `40101` (`HTTP 401`): Access token JWT is well-formed & signed with valid secret/issuer, **only expired** -> `web/src/api/client.ts` catches `40101`, calls `POST /api/v1/auth/refresh` once (queuing concurrent requests), rotates both tokens, and retries transparently.
  - `40100` (`HTTP 401`): Missing `Authorization: Bearer <token>`, malformed token, or invalid signature -> frontend clears auth and redirects to `/sign-in` without attempting refresh.
  - `40102` (`HTTP 401`): Server-side `sys_user_session` is revoked (`revoked_at IS NOT NULL`) or expired, user no longer exists, or `POST /auth/refresh` receives an unknown/reused refresh token hash -> frontend immediately aborts and logs out.
- [ ] **Login & Account Status Codes**:
  - `40103` (`HTTP 401`): Unknown, disabled, or expired `tenantCode`, unknown username, or wrong password on `POST /auth/login` (unified message `"租户、账号或密码错误"` to prevent enumeration — explicitly asserted by `TestMultiTenant`), incrementing per-`tenantId:username` failure counter when tenant resolves.
  - `42900` (`HTTP 429`): Consecutive login failures `>= security.loginMaxFailures` within `loginLockTime`.
  - `40301` (`HTTP 403`): Tenant `status != 1` or `expire_at <= now()` on `POST /auth/refresh` and `TenantGuard` middleware for already-issued tokens (and on login only if default platform tenant `1` itself is inactive).
  - `40302` (`HTTP 403`): User `status != 1`.
  - `40303` (`HTTP 403`): Password change required (`PasswordGuard`: reset or expired password; exempts whitelisted auth ops and platform impersonation sessions).
  - `40304` (`HTTP 403`): Role-mandated MFA setup required (`MFAGuard`: active role has `require_mfa = true`, `features.mfa` is enabled, and user has not bound MFA; exempts whitelisted auth/MFA-setup ops and platform impersonation sessions).
  - `40300` (`HTTP 403`): Authenticated user lacks required `x-permission` or attempts privilege escalation (e.g., non-super-admin modifying/assigning a `builtin` role they do not hold).
- [ ] **Feature Gate & JSON `40400`**:
  - Feature flags are **fail-closed** (unknown or unconfigured flags default to disabled); `tenant` follows `tenant.enabled`; `devtools` is only enabled when `app.env == "dev"` and explicitly turned on.
  - Any route tagged `x-feature: <flag>` returns HTTP `404` + `{ code: 40400, ... }` **before** auth check when `<flag>` is disabled (or unimplemented via `unsupportedFeatures`).
  - `GET /public/config` includes `features: string[]` (sorted enabled feature keys, non-null `[]`) alongside `tenantEnabled`.
  - Any unmatched route under the API server returns HTTP `404` + `{ code: 40400, ... }` JSON envelope (never framework default HTML/plain-text 404).

### C. Auth, Menus, Permissions, Tenancy & Audit Parity
- [ ] **Public Tenant Resolution (`GET /public/tenant/resolve?host=...&code=...`)**:
  - When `tenant.enabled == false`: returns `{ matched: false, source: "disabled" }`.
  - When `tenant.enabled == true`: evaluates `tenant.resolvers` (`subdomain` against `tenant.baseDomain` via `?host=`, `code` via `?code=`) -> returns `{ matched: true, source: "subdomain" | "code", tenantCode, tenantName }` when active, or `{ matched: false, source: "none" }` when unmatched, reserved, disabled, or expired (`source` is `required` in OpenAPI; never reveal disabled/expired status here).
- [ ] **Tenancy Isolation**:
  - Post-login `tenant_id` comes **exclusively from JWT** (never trust headers/body/query).
  - When `tenant.enabled == false`, login always binds to `defaultTenantId = 1` and all tenant-table queries still filter/fill `tenant_id = 1`.
  - Global tables (`sys_tenant`, `sys_tenant_package`, `sys_tenant_package_permission`, `sys_permission`, `sys_config`, `sys_job`, `sys_job_log`) have no `tenant_id`; all other `sys_*` (including tenant-scoped `sys_dict_type`, `sys_dict_data`, `sys_storage_config`, `sys_notify_*`) and business tenant tables enforce `tenant_id`.
- [ ] **Effective Permissions & `GET /auth/me`**:
  - Platform tenant (`id == 1`) user with enabled role `super_admin`: `isSuperAdmin: true`, `permissions: ["*"]`, `DataAll: true`.
  - Other users: `effective_permissions = (union of permissions of user's enabled roles) ∩ (visible permissions for tenant)`. Visible permissions exclude `status != 1`, exclude `platform_only == true` for non-platform tenants (`tenant_id != 1`), exclude permissions whose `feature` flag is disabled, and intersect with `sys_tenant_package_permission` for the tenant's active `package_id` (platform tenant `1` is not restricted by package).
- [ ] **Menu Tree (`GET /auth/menus`)**:
  - Filter visible permissions to user's granted permission IDs, **exclude `type == 'button'`**, **auto-complete all ancestor `dir` nodes** up to `parent_id = 0` so child menus render in the sidebar tree, and sort siblings by `sort ASC, id ASC`.
- [ ] **5-Level DataScope**:
  - Multi-role union: if any enabled role has `all` (or user is `super_admin`), no filter; otherwise union allowed department IDs across `dept_and_child` (via `sys_dept.ancestors`), `dept`, and `custom` (`sys_role_dept`), OR `ownerColumn = currentUserId` when any role has `self`. Apply on both list and single-record `Get`/`Update`/`Delete` (returning `40400` when out of scope).
- [ ] **Audit Middleware & Sensitive Field Masking**:
  - Log all non-`GET` protected routes unless `x-audit: false` (`login`, `refreshToken`, `logout`, `verifyPassword`, `sendVerifyCode`, `register`, `resetPassword`, `verifyMFALogin`, `setupMyMFA`, `oauthCallback`, `markNoticeRead`, `markAllMessagesRead`, `markMessageRead` have `x-audit: false`; login writes to `sys_login_log` instead).
  - Run audit recording so `403xx` rejections are also captured in `sys_operation_log`, and mask JSON keys containing `password`, `passwd`, `secret`, `token`, `apikey`, `api_key`, `privatekey`, `private_key`, `recoverycode`, `recovery_code`, `verifycode`, `verify_code`, `credential` (case-insensitive) — plus `code` on MFA/verification endpoints (`enableMyMFA`, `disableMyMFA`, `verifyMFALogin`, `register`, `resetPassword`) — to `"******"`.
- [ ] **Contract & Integration Suite**:
  - Automated OpenAPI parity test against `contracts/openapi.yaml` passes 100%.
  - Single-tenant and multi-tenant integration tests pass on both PostgreSQL 15+ and MySQL 8.0+.
  - `backends/<lang>/AGENTS.md` created (< 8,000 UTF-8 bytes) and linked from root `AGENTS.md`.
