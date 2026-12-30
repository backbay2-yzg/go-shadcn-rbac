# Iteration & Specification Templates (`rbac-iterate`)

Copy and adapt the appropriate template below based on the iteration tier (`M` vs `L`) and archive requirements.

---

## 1. M-Tier Template: `docs/changes/YYYY-MM-DD-<slug>/plan.md`

```markdown
# <Title>

- **Tier**: M
- **Status**: Active <!-- Active | Verified | Archived -->
- **Created**: YYYY-MM-DD
- **Affected Layers**: `contracts` / `db` / `backends/go` / `web`

## 1. Goal & Non-Goals

- **Goal**: <1-3 sentences describing the user/business outcome>
- **Non-Goals**: <Explicitly excluded scope>

## 2. Impact Matrix

- **Contract (`contracts/openapi.yaml`)**:
  - Operations added/updated: `<operationId>` (`<METHOD> <path>`, `x-permission: "<perm>"`)
  - Error codes (`x-error-codes`): <none or `HHHNN`>
- **Database (`db/migrations/{postgres,mysql}/`)**:
  - Migration version: `<NNNNNN>_<name>.{up,down}.sql` (or `None`)
  - `sys_permission` / `sys_tenant_package_permission` IDs: <`1000..9999` base or `10000+` business IDs, or `None`>
- **Go Backend (`backends/go/`)**:
  - Packages touched: `internal/model`, `internal/module/<x>`, `internal/router`
  - Tenancy / DataScope / Cache invalidation: <`TenantScoped`, `perm.DataScope`, `Perm.Bump*`>
- **Web Frontend (`web/`)**:
  - Files touched: `src/api/{schema.d.ts,types.ts,index.ts}`, `src/features/...`, `src/routes/_authenticated/...`, `src/lib/icons.ts`

## 3. Execution Checklist

- [ ] Update `contracts/openapi.yaml` (`operationId`, `x-permission`, string IDs, camelCase)
- [ ] Add paired `postgres` & `mysql` `.up.sql` / `.down.sql` migrations and seeds (if DB touched)
- [ ] Implement Go model, service, handler, router & unit/contract tests
- [ ] Run `pnpm gen:api`, update `src/api/{types,index}.ts`, and implement UI + `<Can perm="...">`
- [ ] Pass `rbac-verify` M-tier verification gate (including embedded PG integration tests if SQL or auth/perm changed)

## 4. Verification Evidence

- `preflight.mjs --strict`: <pass summary>
- Backend tests: <commands & result>
- Frontend build/lint/test: <commands & result>
```

---

## 2. L-Tier Template 1/3: `docs/changes/YYYY-MM-DD-<slug>/proposal.md`

```markdown
# Proposal: <Title>

- **Tier**: L
- **Status**: Active <!-- Active | Verified | Archived -->
- **Created**: YYYY-MM-DD
- **Target Living Spec**: `docs/specs/<domain>.md`

## 1. Background & Problem

<Why this module or architectural change is needed now, and what gap it solves.>

## 2. Scope

- **In Scope**:
  - <Capability 1>
  - <Capability 2>
- **Out of Scope**:
  - <Deferred item 1>

## 3. Domain & Access Control Summary

| Dimension | Decision |
| :--- | :--- |
| **Tenancy** | Tenant-scoped (`tenant_id` + `model.TenantScoped`) / Global (`platform_only`) |
| **DataScope** | None / `perm.DataScope(ctx, "<tbl>.dept_id", "<tbl>.created_by")` |
| **Feature Gate** | None / `x-feature: <flag>` |
| **Permission Prefix** | `<domain>:<entity>:{list,query,create,update,delete}` |
| **Permission ID Block** | `<10000+ range for business (or 1000..9999 for base), e.g., 10000 + 10100..10104>` |
| **Standard Package Grant** | Inserted into `sys_tenant_package_permission` (`package_id = 1`): Yes / No (`platform_only`) |

## 4. Risks & Compatibility

- **Dual-DB Compatibility (PG 15+ / MySQL 8.0+)**: <notes on indexes, types, soft delete>
- **Backward Compatibility / Migration Rollback**: <how `.down.sql` cleanly reverts schema & seeds>
```

---

## 3. L-Tier Template 2/3: `docs/changes/YYYY-MM-DD-<slug>/design.md`

```markdown
# Technical Design: <Title>

## 1. API Contract (`contracts/openapi.yaml`)

| Method & Path | `operationId` | `x-permission` | `x-feature` | `x-audit` | Summary |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `GET /<domain>/<entities>` | `list<Entities>` | `<domain>:<entity>:list` | — | — | Paginated list |
| `GET /<domain>/<entities>/options` | `list<Entity>Options` | `""` | — | — | Dropdown options (login-only) |
| `GET /<domain>/<entities>/{id}` | `get<Entity>` | `<domain>:<entity>:query` | — | — | Detail by ID |
| `POST /<domain>/<entities>` | `create<Entity>` | `<domain>:<entity>:create` | — | default (`true`) | Create record |
| `PUT /<domain>/<entities>/{id}` | `update<Entity>` | `<domain>:<entity>:update` | — | default (`true`) | Update record |
| `DELETE /<domain>/<entities>/{id}` | `delete<Entity>` | `<domain>:<entity>:delete` | — | default (`true`) | Soft-delete record |

- **Key DTO Schemas**: All Snowflake IDs typed as `string`; timestamps UTC ISO 8601 (`date-time`); list envelope `{ items, total, page, pageSize }`.
- **New `x-error-codes`**: <None, or `HHHNN` definitions>.

## 2. Database & Seed Design (`db/migrations/{postgres,mysql}/<NNNNNN>_<name>`)

### Tables & Indexes
- Table `<tbl>`:
  - `id BIGINT PRIMARY KEY` (Snowflake, no auto-increment)
  - `tenant_id BIGINT NOT NULL` (if tenant-scoped)
  - `dept_id BIGINT NOT NULL DEFAULT 0`, `created_by BIGINT NOT NULL DEFAULT 0` (if DataScope-enabled)
  - `status SMALLINT NOT NULL DEFAULT 1`, `deleted_at BIGINT NOT NULL DEFAULT 0`
  - `created_at` / `updated_at` (`TIMESTAMPTZ` in PG, `DATETIME(3)` in MySQL without `ON UPDATE`)
  - Unique key: `uk_<tbl>_<code>` on `(tenant_id, <code>, deleted_at)`

### Permission Tree & Package Seeds (`10000+` business / `1000..9999` base)

| ID | Parent ID | Type | Title | Code | Path | Icon | PlatformOnly | Package `1` |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `10000` | `0` | `dir` | `<Domain>` | `""` | `/<domain>` | `<IconName>` | `false` | Yes |
| `10100` | `10000` | `menu` | `<Entity>` | `<domain>:<entity>:list` | `/<domain>/<entities>` | `<IconName>` | `false` | Yes |
| `10101` | `10100` | `button` | 查询详情 | `<domain>:<entity>:query` | `""` | `""` | `false` | Yes |
| `10102` | `10100` | `button` | 新增 | `<domain>:<entity>:create` | `""` | `""` | `false` | Yes |
| `10103` | `10100` | `button` | 修改 | `<domain>:<entity>:update` | `""` | `""` | `false` | Yes |
| `10104` | `10100` | `button` | 删除 | `<domain>:<entity>:delete` | `""` | `""` | `false` | Yes |

## 3. Go Backend Design (`backends/go/`)

- **Model (`internal/model/`)**: Embed `Base`, `SoftDelete`, `TenantScoped`; explicit `TableName()`.
- **Module (`internal/module/<x>/{dto,service,handler}.go`)**:
  - Constructor `NewHandler(a *app.App)` / `NewService(a *app.App)` safe when `a == nil` (`Routes(nil)`).
  - Query via `db.From(ctx).Model(&model.<X>{})`, `scoped(ctx)` with `perm.DataScope` on both `List` and `load(ctx, id)`.
  - Zero-value updates via `.Updates(map[string]any{...})`; non-nil `[]T{}` slices; `Perm.Bump*` calls if applicable.
- **Integration Tests (`test/integration/`)**: Cover CRUD, `40000`, `40900`, `40300`, tenant isolation, and `40400` out-of-scope access.

## 4. Frontend Design (`web/`)

- **API**: `pnpm gen:api` -> `src/api/types.ts` aliases -> `src/api/index.ts` `<entity>Api` matching `operationId`.
- **Feature & Route**:
  - `src/features/<domain>/<module>/index.tsx` (`Main`, `PageHeader`, `FilterBar`, `DataTable`, `ConfirmButton`, `<Can perm="...">`, `useListQuery`, `useDialogState`)
  - `src/features/<domain>/<module>/<entity>-form-dialog.tsx` (`FormDialog`, `zod` v4 + `react-hook-form`, `meta: { silent: true }`, `handleServerError(e, form)`)
  - `src/routes/_authenticated/<domain>/<entities>.tsx` matching `sys_permission.path` (`/<domain>/<entities>`)
  - Icon `<IconName>` verified in `src/lib/icons.ts`
```

---

## 4. L-Tier Template 3/3: `docs/changes/YYYY-MM-DD-<slug>/tasks.md`

```markdown
# Tasks: <Title>

> Cross-session rule: Check off `[x]` immediately after verifying each phase. When resuming in a new session, start at the first `[ ]` item.

## Phase 1: Contract & Paired Migrations (`rbac-contract-migration`)
- [ ] Run `node .agents/skills/rbac-verify/scripts/preflight.mjs` to lock migration version & `10000+` permission IDs (or `1000..9999` if base module)
- [ ] Update `contracts/openapi.yaml` with paths, schemas, `operationId`, `x-permission`, and error codes
- [ ] Create `db/migrations/postgres/<NNNNNN>_<name>.{up,down}.sql`
- [ ] Create `db/migrations/mysql/<NNNNNN>_<name>.{up,down}.sql`
- [ ] Verify migration filename parity (`cd backends/go && go test ./internal/infra/db/...`)

## Phase 2: Go Backend & Contract Parity (`rbac-new-module`)
- [ ] Add GORM model in `backends/go/internal/model/`
- [ ] Implement `backends/go/internal/module/<x>/{dto,service,handler}.go`
- [ ] Register routes in `backends/go/internal/router/router.go`
- [ ] Pass `cd backends/go && go vet ./... && go test ./internal/router/...` (`TestRoutesMatchContract`)
- [ ] Add end-to-end integration tests in `backends/go/test/integration/`

## Phase 3: Web API & Pro Page (`rbac-frontend-page`)
- [ ] Run `cd web && pnpm gen:api` and update `web/src/api/types.ts` + `web/src/api/index.ts`
- [ ] Verify menu icon registration in `web/src/lib/icons.ts`
- [ ] Implement `web/src/features/<domain>/<module>/` list page & form dialog with `<Can perm="...">`
- [ ] Add route `web/src/routes/_authenticated/<domain>/<entities>.tsx` matching `sys_permission.path` and run `pnpm gen:routes`

## Phase 4: Full L-Tier Verification (`rbac-verify`)
- [ ] Pass `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`
- [ ] Pass Go `go vet ./...`, unit tests, and embedded PostgreSQL integration tests (`./test/integration/`)
- [ ] Pass Web `pnpm build`, `pnpm lint` (plus `pnpm test` if frontend unit/component tests apply, and advisory `pnpm knip` check on newly added files)

## Phase 5: Living Spec Sync & Archive
- [ ] Create/update `docs/specs/<domain>.md`
- [ ] Record verification outputs below and move change directory to `docs/changes/archive/`

## Session Handoff & Verification Log

- **Last Updated**: YYYY-MM-DD
- **Notes / Decisions**: <any runtime adjustments>
- **Verification Output**: <commands run + pass summary>
```

---

## 5. Living Domain Specification Template: `docs/specs/<domain>.md`

```markdown
# <Domain Name> Specification

- **Status**: Living Baseline
- **Last Updated**: YYYY-MM-DD
- **Code Locations**:
  - Contract: `contracts/openapi.yaml` (tag: `<tag>`)
  - Migrations: `db/migrations/{postgres,mysql}/<NNNNNN>_<name>.*`
  - Go Backend: `backends/go/internal/module/<x>/`, `backends/go/internal/model/`
  - Web Frontend: `web/src/features/<domain>/`, `web/src/routes/_authenticated/<domain>/`

## 1. Domain Overview & Boundaries

<Concise factual description of what this domain owns, how it interacts with core RBAC (tenants, users, depts, dicts), and what lies outside its boundary.>

## 2. Data Model & Invariants

| Table | Scope | Soft Delete | Unique Indexes | Key Columns & Notes |
| :--- | :--- | :--- | :--- | :--- |
| `<tbl>` | Tenant (`tenant_id`) / Global | `deleted_at` (ms) | `(tenant_id, code, deleted_at)` | `dept_id`, `created_by`, `status` (1/2) |

## 3. Permissions, Menus & DataScope

- **Permission ID Range**: `<e.g., 10000 + 10100..10104>` (granted to standard package `1`: Yes/No)
- **Menu Route Mapping**: `sys_permission.path = "/<domain>/<entities>"` -> `web/src/routes/_authenticated/<domain>/<entities>.tsx`
- **Button Codes**: `<domain>:<entity>:query`, `create`, `update`, `delete`
- **DataScope Rule**: <e.g., Filtered via `perm.DataScope(ctx, "<tbl>.dept_id", "<tbl>.created_by")` on both list and single-record load>

## 4. API Contract Summary

| `operationId` | Method & Path | `x-permission` | Key Error Codes |
| :--- | :--- | :--- | :--- |
| `list<Entities>` | `GET /<domain>/<entities>` | `<domain>:<entity>:list` | `40100`, `40300` |
| `create<Entity>` | `POST /<domain>/<entities>` | `<domain>:<entity>:create` | `40000`, `40300`, `40900` |
| `update<Entity>` | `PUT /<domain>/<entities>/{id}` | `<domain>:<entity>:update` | `40000`, `40001`, `40400`, `40900` |
| `delete<Entity>` | `DELETE /<domain>/<entities>/{id}` | `<domain>:<entity>:delete` | `40001`, `40400` |

## 5. Business Rules & Edge Cases

1. <Rule 1: e.g., Reserved codes, status transitions, referential checks before delete>
2. <Rule 2: e.g., Cache invalidation or audit masking behavior>

## 6. Regression Test Coverage

- Integration test entry: `backends/go/test/integration/<file>_test.go` (`Test<Name>`)
```
