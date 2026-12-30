# PostgreSQL 15+ & MySQL 8.0+ SQL Dialect Matrix

Every migration under `db/migrations/postgres/` and `db/migrations/mysql/` must use identical 6-digit version numbers and filenames (`NNNNNN_<name>.up.sql` and `NNNNNN_<name>.down.sql`) and produce identical logical schemas and seed data.

---

## 1. DDL & DML Syntax Comparison Matrix

| Construct | PostgreSQL 15+ (`db/migrations/postgres/`) | MySQL 8.0+ (`db/migrations/mysql/`) | Invariant / Trap |
| :--- | :--- | :--- | :--- |
| **Primary key (Snowflake)** | `id BIGINT PRIMARY KEY` | `id BIGINT NOT NULL PRIMARY KEY` | App generates Snowflake IDs (`model.Base`). **Never** use `SERIAL`, `BIGSERIAL`, or `AUTO_INCREMENT`. |
| **Tenant foreign key** | `tenant_id BIGINT NOT NULL` | `tenant_id BIGINT NOT NULL` | Required on all tenant-scoped tables; omitted on global tables (`sys_tenant`, `sys_tenant_package*`, `sys_permission`, `sys_config`, `sys_job`, `sys_job_log`; note `sys_dict_*` is tenant-scoped since `000026`). |
| **Short string** | `VARCHAR(64) NOT NULL DEFAULT ''` | `VARCHAR(64) NOT NULL DEFAULT ''` | Prefer `NOT NULL DEFAULT ''` over nullable strings for filterable text fields. |
| **Long text / payload** | `TEXT NULL` | `TEXT NULL` (or `MEDIUMTEXT NULL` if > 64 KB) | MySQL 8.0 forbids literal defaults (`DEFAULT ''`) on `TEXT`, `BLOB`, and `JSON` columns (Error 1101); use `MEDIUMTEXT NULL` when UTF-8 payloads can exceed 65,535 bytes (e.g., `sys_notice.content`, `sys_notify_log.content`). |
| **JSON column** | `TEXT NULL` (or `JSONB`) | `TEXT NULL` (or `JSON`) | Avoid PG/MySQL-only JSON SQL operators in GORM business queries; serialize in Go if dialect-agnostic querying is needed. |
| **Status / small enum** | `status SMALLINT NOT NULL DEFAULT 1` | `status SMALLINT NOT NULL DEFAULT 1` | `1` = enabled (`启用`), `2` = disabled (`停用`). |
| **Boolean (DDL)** | `BOOLEAN NOT NULL DEFAULT FALSE` | `TINYINT(1) NOT NULL DEFAULT 0` | Use `TRUE`/`FALSE` in PG DDL and `1`/`0` in MySQL DDL. |
| **Boolean (DML)** | `TRUE` / `FALSE` | `TRUE` / `FALSE` | Both PG 15+ and MySQL 8.0+ accept `TRUE` and `FALSE` in `INSERT`, `UPDATE`, and `WHERE` statements (`000002_seed_data.up.sql` shares identical DML). |
| **Created / updated time** | `TIMESTAMPTZ NOT NULL DEFAULT now()` | `DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)` | Millisecond precision in MySQL (`(3)`). **Never** add `ON UPDATE CURRENT_TIMESTAMP(3)` — GORM writes UTC timestamps explicitly. |
| **Nullable timestamp** | `TIMESTAMPTZ NULL` | `DATETIME(3) NULL` | Used for `expire_at`, `last_login_at`, `revoked_at`, etc. |
| **Soft delete** | `deleted_at BIGINT NOT NULL DEFAULT 0` | `deleted_at BIGINT NOT NULL DEFAULT 0` | Epoch milliseconds (`0` = not deleted). Must appear in every unique index on soft-deleted tables. |
| **Table options trailer** | *(none)* | `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;` | Mandatory on every MySQL `CREATE TABLE`. |
| **Unique index** | `CREATE UNIQUE INDEX uk_x ON tbl (tenant_id, code, deleted_at);` | Inline `UNIQUE KEY uk_x (tenant_id, code, deleted_at)` or `CREATE UNIQUE INDEX uk_x ON tbl (...);` | Always include `deleted_at` (and `tenant_id` for tenant tables) so soft-deleted codes can be reused cleanly. |
| **Secondary index** | `CREATE INDEX idx_x ON tbl (tenant_id, dept_id);` | Inline `KEY idx_x (tenant_id, dept_id)` or `CREATE INDEX idx_x ON tbl (...);` | Prefix secondary indexes on tenant tables with `tenant_id`. |
| **Drop index** | `DROP INDEX IF EXISTS uk_x;` | `DROP INDEX uk_x ON tbl;` | PG forbids `ON tbl`; MySQL requires `ON tbl` and does **not** support `IF EXISTS` on `DROP INDEX`. |
| **Add / drop column** | `ALTER TABLE tbl ADD COLUMN col VARCHAR(64) NOT NULL DEFAULT '';`<br>`ALTER TABLE tbl DROP COLUMN col;` | `ALTER TABLE tbl ADD COLUMN col VARCHAR(64) NOT NULL DEFAULT '';`<br>`ALTER TABLE tbl DROP COLUMN col;` | MySQL 8.0 does **not** support `ADD COLUMN IF NOT EXISTS` or `DROP COLUMN IF EXISTS` — keep `.up.sql` and `.down.sql` deterministic without `IF [NOT] EXISTS` on columns. |
| **Drop table** | `DROP TABLE IF EXISTS tbl;` | `DROP TABLE IF EXISTS tbl;` | Identical in both dialects. Drop child/join tables before parent tables in `.down.sql`. |

---

## 2. Canonical Paired Migration Templates

### Template A: New Tenant-Scoped Business Table (with DataScope + Seeds)

#### `db/migrations/postgres/000003_add_biz_order.up.sql`
```sql
CREATE TABLE biz_order (
    id          BIGINT        PRIMARY KEY,
    tenant_id   BIGINT        NOT NULL,
    dept_id     BIGINT        NOT NULL DEFAULT 0,
    order_no    VARCHAR(64)   NOT NULL,
    title       VARCHAR(128)  NOT NULL,
    amount_fen  BIGINT        NOT NULL DEFAULT 0,
    status      SMALLINT      NOT NULL DEFAULT 1,
    remark      VARCHAR(255)  NOT NULL DEFAULT '',
    detail      TEXT          NULL,
    created_by  BIGINT        NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ   NOT NULL DEFAULT now(),
    deleted_at  BIGINT        NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uk_biz_order_no ON biz_order (tenant_id, order_no, deleted_at);
CREATE INDEX idx_biz_order_dept ON biz_order (tenant_id, dept_id);
CREATE INDEX idx_biz_order_created ON biz_order (tenant_id, created_at);

-- Menu & button permission seeds (derived business range 10000+)
INSERT INTO sys_permission (id, parent_id, type, title, code, path, icon, sort, visible, keep_alive, platform_only, feature) VALUES
(10000, 0,     'dir',    '业务管理', '',                 '/biz',        'Briefcase',    40, TRUE, TRUE, FALSE, ''),
(10100, 10000, 'menu',   '订单管理', 'biz:order:list',   '/biz/orders', 'ShoppingCart', 1,  TRUE, TRUE, FALSE, ''),
(10101, 10100, 'button', '订单详情', 'biz:order:query',  '', '', 1, TRUE, TRUE, FALSE, ''),
(10102, 10100, 'button', '新增订单', 'biz:order:create', '', '', 2, TRUE, TRUE, FALSE, ''),
(10103, 10100, 'button', '修改订单', 'biz:order:update', '', '', 3, TRUE, TRUE, FALSE, ''),
(10104, 10100, 'button', '删除订单', 'biz:order:delete', '', '', 4, TRUE, TRUE, FALSE, '');

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id BETWEEN 10000 AND 10104 AND platform_only = FALSE;
```

#### `db/migrations/mysql/000003_add_biz_order.up.sql`
```sql
CREATE TABLE biz_order (
    id          BIGINT        NOT NULL PRIMARY KEY,
    tenant_id   BIGINT        NOT NULL,
    dept_id     BIGINT        NOT NULL DEFAULT 0,
    order_no    VARCHAR(64)   NOT NULL,
    title       VARCHAR(128)  NOT NULL,
    amount_fen  BIGINT        NOT NULL DEFAULT 0,
    status      SMALLINT      NOT NULL DEFAULT 1,
    remark      VARCHAR(255)  NOT NULL DEFAULT '',
    detail      TEXT          NULL,
    created_by  BIGINT        NOT NULL DEFAULT 0,
    created_at  DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at  BIGINT        NOT NULL DEFAULT 0,
    UNIQUE KEY uk_biz_order_no (tenant_id, order_no, deleted_at),
    KEY idx_biz_order_dept (tenant_id, dept_id),
    KEY idx_biz_order_created (tenant_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- DML is identical across PostgreSQL 15+ and MySQL 8.0+
INSERT INTO sys_permission (id, parent_id, type, title, code, path, icon, sort, visible, keep_alive, platform_only, feature) VALUES
(10000, 0,     'dir',    '业务管理', '',                 '/biz',        'Briefcase',    40, TRUE, TRUE, FALSE, ''),
(10100, 10000, 'menu',   '订单管理', 'biz:order:list',   '/biz/orders', 'ShoppingCart', 1,  TRUE, TRUE, FALSE, ''),
(10101, 10100, 'button', '订单详情', 'biz:order:query',  '', '', 1, TRUE, TRUE, FALSE, ''),
(10102, 10100, 'button', '新增订单', 'biz:order:create', '', '', 2, TRUE, TRUE, FALSE, ''),
(10103, 10100, 'button', '修改订单', 'biz:order:update', '', '', 3, TRUE, TRUE, FALSE, ''),
(10104, 10100, 'button', '删除订单', 'biz:order:delete', '', '', 4, TRUE, TRUE, FALSE, '');

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id BETWEEN 10000 AND 10104 AND platform_only = FALSE;
```

#### `db/migrations/{postgres,mysql}/000003_add_biz_order.down.sql` (Identical in Both Directories)
```sql
DELETE FROM sys_role_permission WHERE permission_id BETWEEN 10000 AND 10104;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 10000 AND 10104;
DELETE FROM sys_permission WHERE id BETWEEN 10000 AND 10104;

DROP TABLE IF EXISTS biz_order;
```

---

### Template B: Incremental Column + Index Migration (`ALTER TABLE`)

#### PostgreSQL `.up.sql` vs MySQL `.up.sql`
```sql
-- PostgreSQL .up.sql
ALTER TABLE sys_role ADD COLUMN built_tag VARCHAR(32) NOT NULL DEFAULT '';
CREATE INDEX idx_role_tag ON sys_role (tenant_id, built_tag);

-- MySQL .up.sql (identical here; note boolean columns would use BOOLEAN vs TINYINT(1))
ALTER TABLE sys_role ADD COLUMN built_tag VARCHAR(32) NOT NULL DEFAULT '';
CREATE INDEX idx_role_tag ON sys_role (tenant_id, built_tag);
```

#### PostgreSQL `.down.sql` vs MySQL `.down.sql` (Notice `DROP INDEX` Divergence!)
```sql
-- db/migrations/postgres/NNNNNN_add_role_tag.down.sql
DROP INDEX IF EXISTS idx_role_tag;
ALTER TABLE sys_role DROP COLUMN built_tag;
```
```sql
-- db/migrations/mysql/NNNNNN_add_role_tag.down.sql
DROP INDEX idx_role_tag ON sys_role;
ALTER TABLE sys_role DROP COLUMN built_tag;
```

---

## 3. `sys_permission` Hierarchy & Field Invariants

Backend validation (`internal/module/permission/permission.go`) and frontend navigation (`web/src/stores/auth-store.ts`) enforce these rules:

| `type` | Allowed `parent_id` | `code` | `path` | `icon` | Notes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `'dir'` | `0` or another `'dir'` | `''` | Group prefix (e.g. `'/biz'`) | Registered Lucide name (e.g. `'Briefcase'`) | Sidebar collapsible group; `GET /auth/menus` auto-includes ancestor `dir` nodes. |
| `'menu'` | `0` or `'dir'` (**never** `'menu'`) | List permission (e.g. `'biz:order:list'`) | Exact frontend route (e.g. `'/biz/orders'`, **required**) | Registered Lucide name | Required for `/_authenticated` route guard (`canAccess`) and `TabsBar` tab title. |
| `'button'` | `'menu'` **only** (never `0` or `'dir'`) | Action permission (**required**, unique) | `''` (must be empty) | `''` (must be empty) | Excluded from `GET /auth/menus`; returned in `GET /auth/me` `permissions[]` for `<Can>` and API auth. |
| `'link'` | `0` or `'dir'` | Optional permission code | External URL (`https://...`, **required**) | Registered Lucide name | Opens external link from sidebar. |

---

## 4. Common Pitfalls Checklist

1. **Using `SERIAL` / `AUTO_INCREMENT`**: Breaks Snowflake ID consistency and paired schema assumptions. Always use `BIGINT PRIMARY KEY`.
2. **Omitting `deleted_at` or `tenant_id` in unique indexes**: Causes `40900` unique constraint failures after soft-deleting a record or when two tenants create the same `code`/`username`.
3. **MySQL Error 1101 on `TEXT` / `JSON` default**: Writing `detail TEXT NOT NULL DEFAULT ''` passes in PostgreSQL but fails in MySQL 8.0. Use `TEXT NULL` (or `VARCHAR(n) NOT NULL DEFAULT ''` when bounded).
4. **MySQL syntax error on `DROP INDEX IF EXISTS` or `ADD COLUMN IF NOT EXISTS`**: MySQL 8.0 supports neither syntax. Use `DROP INDEX idx_name ON tbl_name;` in MySQL `.down.sql` and plain `ALTER TABLE tbl ADD COLUMN ...`.
5. **Adding `ON UPDATE CURRENT_TIMESTAMP(3)` in MySQL**: Can overwrite UTC timestamps with server-local timezone on raw updates. Let GORM maintain `updated_at`.
6. **Nesting `button` under `dir` or `menu` under `menu`**: Violates `permission.Service.validate` (`40000` error when editing menus in UI) and breaks permission tree assignment semantics.
7. **Forgetting `sys_tenant_package_permission` (`package_id = 1`)**: Platform `super_admin` sees all permissions regardless of package, hiding the bug until a normal tenant logs in and gets `40300` / missing menus.
8. **Orphaned rows in `.down.sql`**: No foreign keys exist on `sys_role_permission` or `sys_tenant_package_permission`; rolling back permissions without deleting from all 3 tables leaves dangling `permission_id` grants.
