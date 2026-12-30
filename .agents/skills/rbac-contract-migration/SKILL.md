---
name: rbac-contract-migration
description: >-
  Use this skill when adding or modifying API endpoints, request/response schemas,
  permission codes, or error codes in contracts/openapi.yaml, or when authoring
  paired PostgreSQL and MySQL migrations in db/migrations/{postgres,mysql}/
  (including sys_permission and sys_tenant_package_permission seed updates). Do
  not use for full-stack new module scaffolding end-to-end (use rbac-new-module)
  or pure frontend UI work (use rbac-frontend-page).
---

# Contract & Dual-Database Migration Workflow

Follow this procedure whenever changing `contracts/openapi.yaml` or `db/migrations/{postgres,mysql}/`. This repository is strictly **contract-first** and **dual-database (PostgreSQL 15+ & MySQL 8.0+)**: every API or schema change must keep the contract, paired migrations, Go route table, and generated frontend types synchronized.

For exact PostgreSQL vs MySQL DDL/DML syntax mappings, `ALTER TABLE` rules, and copy-paste SQL templates, read [sql-dialect-matrix.md](./references/sql-dialect-matrix.md).

---

## Step 1: Load Subdirectory Rules & Run Preflight

1. **Load subdirectory `AGENTS.md` on demand**: When your working directory is the repository root, subdirectory rule files are not preloaded. Read `db/AGENTS.md` before writing migrations (and `backends/go/AGENTS.md` or `web/AGENTS.md` if syncing Go routes or frontend API wrappers).
2. **Inspect migration numbering & occupied permission IDs**:
   ```bash
   node .agents/skills/rbac-verify/scripts/preflight.mjs
   ```
   Confirm from the preflight output:
   - Existing `db/migrations/postgres/` and `db/migrations/mysql/` files are paired with zero drift.
   - The **next 6-digit migration version** (e.g., `000003`).
   - Currently occupied `sys_permission` ID ranges. Base seeds reserve **`1000..9999`** (`1000` system, `2000` monitor, `3000` tenant, `4000` files, `5000` messages, `6000` devtools, `7000..9999` reserved; `000002_seed_data.down.sql` deletes initial seeds `BETWEEN 1000 AND 3999`). **All derived business modules must allocate IDs starting at `10000+`** (typically in blocks of 100 or 1000).

---

## Step 2: Update `contracts/openapi.yaml` First

Edit `contracts/openapi.yaml` (OpenAPI `3.1.0`) **before** modifying backend handlers or frontend API code. `TestRoutesMatchContract` (`backends/go/internal/router/contract_test.go`) enforces strict parity across all 6 operation attributes:

### Operation-Level Checklist

- **`METHOD + path`**: Use `{id}` in OpenAPI paths (mapped to `:id` in Gin `internal/router/router.go`).
- **`operationId`**: Globally unique `camelCase` verb-noun identifier (e.g., `listOrders`, `getOrder`, `createOrder`, `updateOrder`, `deleteOrder`). Must match `Route.OperationID` in Go and the wrapper method name in `web/src/api/index.ts`.
- **Authentication & `x-permission`**:
  - **Public endpoint** (no JWT): Declare `security: []` (`Route.Public = true`) and omit `x-permission`.
  - **Login-only endpoint** (any authenticated user, e.g., `/options` or profile endpoints): Declare `x-permission: ''` (`Route.Perm = ""`). **Never omit `x-permission` on non-public operations** — `TestRoutesMatchContract` fails if a protected endpoint lacks `x-permission`.
  - **RBAC-guarded endpoint**: Declare `x-permission: <domain>:<resource>:<action>` (e.g., `biz:order:list`, `biz:order:create`), matching `Route.Perm` and `sys_permission.code`.
- **`x-feature`** *(optional)*: Feature flag required by the endpoint (e.g., `x-feature: tenant`, `notice`, `job`, `devtools`), matching `Route.Feature`. Unknown or disabled features default to closed (fail-closed) and return `40400`; `devtools` is only allowed when `app.env == "dev"`.
- **`x-audit`** *(optional, non-`GET` only)*: Non-`GET` operations are audited into `sys_operation_log` by default. Declare `x-audit: false` (`Route.NoAudit = true`) **only** on endpoints that must skip operation logging (such as `/auth/login`, `/auth/refresh`, `/auth/logout`).

### Schema & Response Envelope Checklist

- **Unified response envelope**: Wrap every response in `$ref: '#/components/schemas/Envelope'` (`{ code, message, data, requestId, errors? }`, `code = 0` on success) or reuse `#/components/responses/{Ok,Created,Error,IdList}`.
- **Error codes (`HHHNN`)**: 5-digit integer whose first 3 digits match the HTTP status code. Register any new error code in top-level `x-error-codes` (and mirror it in `backends/go/internal/pkg/errs` and `web/src/api/client.ts` `ErrorCode`).
- **Snowflake IDs as strings**: Reference `$ref: '#/components/schemas/ID'` (`type: string`, `pattern: '^[0-9]+$'`) for all primary keys, foreign keys (`deptId`, `parentId`, `roleIds`), and `IdPath`. Never expose 64-bit integer IDs as JSON `integer`.
- **Timestamps**: Always UTC ISO 8601 (`type: string, format: date-time`, or `type: [string, 'null'], format: date-time` for nullable timestamps).
- **Naming & pagination**: All JSON properties and query params use `camelCase`. Paginated endpoints accept `$ref: '#/components/parameters/Page'` (`page`) and `PageSize` (`pageSize`), and return `{ items, total, page, pageSize }` via `allOf` with `$ref: '#/components/schemas/PageMeta'`.
- **Status**: Reuse `$ref: '#/components/schemas/Status'` (`1` = enabled, `2` = disabled).

---

## Step 3: Author Paired PostgreSQL & MySQL Migrations

Consult [sql-dialect-matrix.md](./references/sql-dialect-matrix.md) and create **4 files** with the exact same version prefix and snake_case name (`TestMigrationsParity` fails on any filename mismatch):

- `db/migrations/postgres/NNNNNN_<name>.up.sql`
- `db/migrations/postgres/NNNNNN_<name>.down.sql`
- `db/migrations/mysql/NNNNNN_<name>.up.sql`
- `db/migrations/mysql/NNNNNN_<name>.down.sql`

### Mandatory Schema Invariants

1. **Primary keys**: `id BIGINT PRIMARY KEY` (PG) / `id BIGINT NOT NULL PRIMARY KEY` (MySQL). IDs are generated by the application's Snowflake generator — **never** use `SERIAL`, `BIGSERIAL`, or `AUTO_INCREMENT`.
2. **Multi-tenancy & DataScope columns**:
   - Tenant-scoped tables must include `tenant_id BIGINT NOT NULL` (populated as `1` when multi-tenancy is disabled). Global tables (`sys_tenant`, `sys_tenant_package*`, `sys_permission`, `sys_config`, `sys_job`, `sys_job_log`) omit `tenant_id` (`sys_dict_*` has been tenant-scoped since migration `000026`).
   - Tables subject to department/owner `DataScope` must include `dept_id BIGINT NOT NULL DEFAULT 0`, `created_by BIGINT NOT NULL DEFAULT 0`, and index `(tenant_id, dept_id)`.
3. **Soft delete & unique indexes**:
   - Soft-deleted tables include `deleted_at BIGINT NOT NULL DEFAULT 0` (epoch milliseconds; `0` = active).
   - Every unique index on a soft-deleted global table must include `(..., deleted_at)`.
   - Every unique index on a soft-deleted tenant table must include `(tenant_id, ..., deleted_at)`.
4. **Dialect traps**:
   - **Timestamps**: PG `TIMESTAMPTZ NOT NULL DEFAULT now()` vs MySQL `DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)` (**never** add `ON UPDATE CURRENT_TIMESTAMP`).
   - **Booleans**: PG DDL `BOOLEAN NOT NULL DEFAULT FALSE` vs MySQL DDL `TINYINT(1) NOT NULL DEFAULT 0` (`TRUE`/`FALSE` literals work in DML for both).
   - **MySQL table trailer & `TEXT`/`JSON`**: Every MySQL `CREATE TABLE` must end with `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;`. Never put a literal `DEFAULT ''` on MySQL `TEXT`, `BLOB`, or `JSON` columns.
   - **Dropping indexes**: PG uses `DROP INDEX IF EXISTS uk_name;` (no table name), whereas MySQL uses `DROP INDEX uk_name ON tbl_name;` (no `IF EXISTS`).

---

## Step 4: Seed `sys_permission`, Standard Package & Icons

When adding or changing menus or button permissions, keep all 4 places consistent:

1. **Strict `sys_permission` parent hierarchy** (enforced by `internal/module/permission/permission.go` and frontend menu indexing):
   - `dir`, `menu`, and `link` nodes may **only** have `parent_id = 0` or a `dir` (`menu` **cannot** be nested under another `menu`).
   - `button` nodes may **only** hang under a `menu` (never `0` or `dir`), must have a non-empty unique `code`, and must set `path = ''` and `icon = ''`.
   - `menu` and `link` nodes must have a non-empty `path`. For `menu`, `path` **must match** the TanStack Router route path (e.g., `/biz/orders`), otherwise `web/src/routes/_authenticated/route.tsx` redirects every user (even `super_admin`) to `/403`.
2. **Standard Tenant Package (`package_id = 1`)**:
   - Platform `super_admin` bypasses package checks, which hides missing package grants during admin testing. Except for opt-in enterprise base capabilities explicitly omitted from the default standard package (such as `4200..4203` `files:storage:*`), always grant new base or business non-platform permissions (`platform_only = FALSE`) to `package_id = 1` (existing custom packages do **not** receive new permissions automatically and must be granted manually by platform admins):
     ```sql
     INSERT INTO sys_tenant_package_permission (package_id, permission_id)
     SELECT 1, id FROM sys_permission WHERE id BETWEEN 10000 AND 10099 AND platform_only = FALSE;
     ```
3. **3-table reversible `.down.sql` cleanup** (no foreign-key cascades exist in the schema):
   ```sql
   DELETE FROM sys_role_permission WHERE permission_id BETWEEN 10000 AND 10099;
   DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 10000 AND 10099;
   DELETE FROM sys_permission WHERE id BETWEEN 10000 AND 10099;
   ```
4. **Frontend icon registry check**:
   - Every non-empty `icon` name seeded in `sys_permission` must exist in `web/src/lib/icons.ts` (`iconRegistry`). If using a new Lucide icon, register it in `web/src/lib/icons.ts` (see [rbac-frontend-page](../rbac-frontend-page/SKILL.md)).

---

## Step 5: Sync Route Table, Regenerate Types & Verify

1. **Go route parity**: If endpoints were added, removed, or re-attributed in `contracts/openapi.yaml`, update `Routes(a *app.App)` in `backends/go/internal/router/router.go` so `TestRoutesMatchContract` stays green (never dereference `a` inside `NewHandler(a)` / `NewService(a)` because the contract test invokes `Routes(nil)`).
2. **Immediate fast checks** (regenerate frontend types first so `preflight.mjs --strict` sees the updated `schema.d.ts`):
   ```bash
   cd web && pnpm gen:api
   cd backends/go && go test -count=1 ./internal/router/... ./internal/infra/db/...
   node .agents/skills/rbac-verify/scripts/preflight.mjs --strict
   ```
3. **Full verification**: Whenever SQL migrations or permission rules are modified, execute [rbac-verify](../rbac-verify/SKILL.md) (including embedded PostgreSQL migration and integration tests) before marking the task complete.
