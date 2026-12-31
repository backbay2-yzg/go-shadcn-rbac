---
name: rbac-new-module
description: >-
  Guides creating a brand-new full-stack business module end-to-end across
  contracts/openapi.yaml, paired PostgreSQL and MySQL migrations with sys_permission
  seeds, Go model/module/router/integration tests, and React Pro CRUD pages. Use
  when adding a new business entity or CRUD module from scratch, rather than making
  incremental edits to an existing module.
---

# Full-Stack New Module SOP (`rbac-new-module`)

Follow this strict 6-step contract-first pipeline whenever adding a new business module to the repository. Because adding a full-stack module is an **L-tier** change, track progress under `docs/changes/YYYY-MM-DD-<slug>/` if invoked via [rbac-iterate](../rbac-iterate/SKILL.md).

## Step 1: Load Subdirectory Rules, Run Preflight & Lock Domain Model

1. **Read subdirectory `AGENTS.md` files on demand**:
   - When CWD is the repository root, subdirectory rules are **not** preloaded. Read `db/AGENTS.md`, `backends/go/AGENTS.md`, and `web/AGENTS.md` before writing files in those layers.
2. **Run preflight to inspect migration version & permission IDs**:
   ```bash
   node .agents/skills/rbac-verify/scripts/preflight.mjs
   ```
   Note the next 6-digit migration number (e.g., `000003`) and occupied `sys_permission` ID blocks (`1000..9999` are reserved by base RBAC seeds; allocate derived business modules in `10000+` blocks such as `10000..10099`).
3. **Lock 5 domain modeling decisions before touching code**:
   - **Tenancy**: Tenant-scoped (`tenant_id` column + `model.TenantScoped`, standard for business data) vs Global (no `tenant_id`, typically `platform_only` or shared config).
   - **Soft Delete & Uniqueness**: Include `deleted_at BIGINT NOT NULL DEFAULT 0` (`model.SoftDelete`); every unique index on a soft-deleted tenant table must include `(tenant_id, <cols>, deleted_at)`.
   - **DataScope**: If records belong to a department/creator and obey role DataScope (`all`, `dept_and_child`, `dept`, `self`, `custom`), include `dept_id BIGINT NOT NULL DEFAULT 0` and `created_by BIGINT NOT NULL DEFAULT 0`.
   - **Platform / Feature Gate**: Decide whether routes and menus set `platform_only` or `x-feature` / `Route.Feature` / `sys_permission.feature`.
   - **Menu Path, Icon & Permission Codes**:
     - Menu `path` (e.g., `/biz/orders`) must match the TanStack route `/_authenticated/biz/orders.tsx`.
     - Menu `code` is the list permission (`biz:order:list`); child `button` codes (`biz:order:query`, `create`, `update`, `delete`) hang **directly under the `menu`** (never under `0` or a `dir`).
     - Menu `icon` must exist in `web/src/lib/icons.ts`.

## Step 2: Define OpenAPI 3.1 Contract (`contracts/openapi.yaml`)

Follow [rbac-contract-migration](../rbac-contract-migration/SKILL.md) to add schemas and endpoints first:
- Every operation declares a unique camelCase `operationId`.
- Every non-public operation declares `x-permission` (use `""` for login-only helper endpoints like `/options`; use `security: []` only for public routes).
- Declare `x-feature` if feature-gated, `x-audit: false` only on write routes that must skip operation logging, and register any new `HHHNN` error codes under `x-error-codes`.
- Serialize all Snowflake IDs as `type: string`, timestamps as UTC ISO 8601 `format: date-time`, fields in camelCase, and paginated responses as `{ items, total, page, pageSize }`.

## Step 3: Write Paired PG & MySQL Migrations + Permission Seeds

Follow [rbac-contract-migration](../rbac-contract-migration/SKILL.md) to create all 4 files with identical 6-digit prefix and slug:
- `db/migrations/postgres/<NNNNNN>_<name>.up.sql` & `.down.sql`
- `db/migrations/mysql/<NNNNNN>_<name>.up.sql` & `.down.sql`

Verify before moving to Go code:
- `BIGINT` Snowflake PKs (never `SERIAL` / `AUTO_INCREMENT`), `TIMESTAMPTZ` (PG) vs `DATETIME(3)` (MySQL, no `ON UPDATE`), `BOOLEAN` (PG) vs `TINYINT(1)` (MySQL), MySQL `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`.
- Insert `sys_permission` rows (`10000+` for derived business modules, or the designated `1000..9999` block for base modules) and grant non-`platform_only` IDs to standard package `1` in `sys_tenant_package_permission` (except opt-in enterprise/add-on capabilities such as `4200..4203` `files:storage:*` that are intentionally omitted from standard package `1`).
- `.down.sql` deletes from `sys_role_permission`, `sys_tenant_package_permission`, and `sys_permission`, then `DROP TABLE IF EXISTS`.
- Quick parity check:
  ```bash
  cd backends/go && go test ./internal/infra/db/...
  ```

## Step 4: Implement Go Model, Module, Router & Integration Tests

Follow the canonical idioms and full code skeleton in [go-module-pattern.md](./references/go-module-pattern.md) (modeled on `backends/go/internal/module/role/` and `user/`):

1. **Model (`backends/go/internal/model/`)**:
   - Add struct in `models.go` (or `<entity>.go`) embedding `Base`, `SoftDelete`, and `TenantScoped` (if tenant-scoped) with explicit `TableName() string`.
2. **Module (`backends/go/internal/module/<x>/{dto,service,handler}.go`)**:
   - **`Routes(nil)` constructor safety**: `NewHandler(a *app.App)` and `NewService(a *app.App)` must **never** dereference `a` during construction because `TestRoutesMatchContract` calls `Routes(nil)`.
   - **Tenant callback safety**: Always query through `db.From(ctx).Model(&model.X{})` or typed structs — **never** call `db.Table("...")` (which leaves `Statement.Schema == nil` and causes `tenant_plugin.go` to fail closed with `db.ErrTenantMissing` unless `ctxkit.SkipTenant(ctx)` is explicitly set).
   - **DataScope consistency**: Apply table-qualified `perm.DataScope(ctx, "<tbl>.dept_id", "<tbl>.created_by")` on **both** `List` and single-record `load(ctx, id)` (`Get`/`Update`/`Delete`), and populate `CreatedBy: ctxkit.UserID(ctx)` on `Create`.
   - **GORM & JSON safety**: Use `.Updates(map[string]any{...})` for zero-value updates (`0`, `""`, `false`), initialize empty slices to `[]T{}` (never `nil`), use `httpx.*` / `query.*` / `errs.*` and custom `binding` validator tags (`code`, `lowercode`, `slug`), and call `s.app.Perm.Bump*` whenever role/permission/dept/package state mutates.
3. **Router (`backends/go/internal/router/router.go`)**:
   - Register every `Route{Method, Path, OperationID, Perm, Public, Feature, NoAudit, Handler}` matching `contracts/openapi.yaml`.
   - Run contract parity test immediately:
     ```bash
     cd backends/go && go test ./internal/router/...
     ```
4. **Integration Tests (`backends/go/test/integration/`)**:
   - Add end-to-end HTTP integration coverage testing CRUD lifecycle, `40000` validation errors, `40900` duplicate code/key conflicts, `40300` permission enforcement, tenant isolation, and `40400` out-of-DataScope record access.

## Step 5: Generate API Types & Build Frontend Pro Page

Follow [rbac-frontend-page](../rbac-frontend-page/SKILL.md):
1. Run `cd web && pnpm gen:api` to regenerate `web/src/api/schema.d.ts` from `contracts/openapi.yaml`.
2. Export clean type aliases in `web/src/api/types.ts` and add `<entity>Api` functions in `web/src/api/index.ts` matching `operationId` names.
3. Confirm the menu icon is registered in `web/src/lib/icons.ts`.
4. Build `web/src/features/<domain>/<module>/` using `Main`, `PageHeader`, `FilterBar`, `DataTable`, `FormDialog`, `ConfirmButton`, `StatusBadge`, `useListQuery`, `useDialogState` (default export), `<Can perm="...">`, and `useMutation({ meta: { silent: true }, onError: (e) => handleServerError(e, form) })`.
5. Add thin route wrapper `web/src/routes/_authenticated/<domain>/<entities>.tsx` whose route path matches `sys_permission` (`type='menu'`) `path` (preventing `/403` route-guard redirect and enabling multi-tab titles), then run `cd web && pnpm gen:routes`.

## Step 6: Execute L-Tier Verification Gate

Activate [rbac-verify](../rbac-verify/SKILL.md) and run the complete L-tier suite before finishing:
- `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`
- `backends/go`: `go vet ./...`, `go test -count=1 ./...`, and embedded PostgreSQL integration tests (`./test/integration/`).
- `web`: `pnpm gen:api`, `pnpm build`, `pnpm lint` (plus `pnpm test` if frontend tests were added or affected, and advisory `pnpm knip` check on newly added files only).
