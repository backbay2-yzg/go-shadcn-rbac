# db/AGENTS.md — 双数据库迁移与权限种子规则

本文件约束 `db/migrations/{postgres,mysql}/` 的表结构与种子编写规范。全局铁律见根目录 [AGENTS.md](../AGENTS.md)。

## 1. 双库成对约束与命名

- `db/migrations/postgres/` 与 `db/migrations/mysql/` 必须**同 6 位编号、同文件名、同时包含 `.up.sql` 与 `.down.sql`**（每次变更共 4 个文件，如 `000003_add_notice.{up,down}.sql`）。
- 编写前先运行 `node .agents/skills/rbac-verify/scripts/preflight.mjs` 查看下一个可用迁移编号及已占用的 `sys_permission` ID 号段。
- 完成后由 `backends/go/internal/infra/db/migrate_test.go`（`TestMigrationsParity`）与 `preflight.mjs` 双重校验。

## 2. 主键、软删除、状态与多租户索引铁律

- **雪花主键**：主键由应用层生成，一律定义为 `BIGINT PRIMARY KEY`（PG）/ `BIGINT NOT NULL PRIMARY KEY`（MySQL），**严禁使用 `SERIAL`、`BIGSERIAL` 或 `AUTO_INCREMENT`**。
- **通用列约定**：
  - 状态列：`status SMALLINT NOT NULL DEFAULT 1`（`1` 启用 / `2` 停用）。
  - 软删除列：`deleted_at BIGINT NOT NULL DEFAULT 0`（毫秒时间戳，`0` 表示未删除）。
  - 多租户与数据权限列：租户表必含 `tenant_id BIGINT NOT NULL`；需要接入 `perm.DataScope` 的业务表还须包含 `dept_id BIGINT NOT NULL DEFAULT 0` 与 `created_by BIGINT NOT NULL DEFAULT 0`。全局表（`sys_tenant`、`sys_tenant_package*`、`sys_permission`、`sys_config`、`sys_job`、`sys_job_log`）不含 `tenant_id`。
- **唯一索引必含 `deleted_at`（租户表必含 `tenant_id`）**：
  - 全局软删表：`(code, deleted_at)`
  - 租户软删表：`(tenant_id, code, deleted_at)`

## 3. PostgreSQL 15+ vs MySQL 8.0+ 方言对照表

| 维度 | PostgreSQL (`postgres/`) | MySQL 8.0+ (`mysql/`) |
| :--- | :--- | :--- |
| 建表尾部声明 | 无（标准分号结尾） | 必带 `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;` |
| 非空时间列 | `TIMESTAMPTZ NOT NULL DEFAULT now()` | `DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)`（**禁止**加 `ON UPDATE`，由 GORM 写 UTC） |
| 可空时间列 | `TIMESTAMPTZ NULL` | `DATETIME(3) NULL` |
| 布尔列（DDL） | `BOOLEAN NOT NULL DEFAULT TRUE` / `FALSE` | `TINYINT(1) NOT NULL DEFAULT 1` / `0` |
| 布尔字面量（DML） | `TRUE` / `FALSE` | `TRUE` / `FALSE`（DML `INSERT`/`WHERE` 两库可共用同一语法） |
| 长文本 / JSON | `TEXT` 可设默认值 | `TEXT` / `JSON` **严禁设置 `DEFAULT`**（写成 `TEXT NULL`） |
| 唯一索引定义 | 表外 `CREATE UNIQUE INDEX uk_x ON tbl (...);` | 表内 `UNIQUE KEY uk_x (...)` 或表外 `CREATE UNIQUE INDEX uk_x ON tbl (...);` |
| 删除索引（`.down.sql`） | `DROP INDEX IF EXISTS uk_x;` | `DROP INDEX uk_x ON tbl;`（MySQL `DROP INDEX` **不支持 `IF EXISTS`**） |

## 4. `sys_permission` 权限种子与回滚规范

1. **ID 号段规划（千位段 = 目录，百位段 = 菜单，个位 = 按钮）**：
   - `1000..9999` 为基座保留号段（`1000` 系统管理、`2000` 系统监控、`3000` 租户管理、`4000` 文件中心、`5000` 消息中心、`6000` 开发工具、`7000..9999` 预留；`000002_seed_data.down.sql` 清理初始种子 `BETWEEN 1000 AND 3999`，后续基座迁移各自清理自身插入的号段）。
   - **派生业务模块必须从 `10000` 起分配**（建议每业务域目录占千位如 `10000`，每个菜单占百位如 `10100`，其下按钮使用 `10101..10199`）。
2. **严格树层级与功能开关约束**（前后端共同强制校验）：
   - `dir`、`menu`、`link` 的 `parent_id` **只能是 `0` 或某个 `dir` 的 ID**（`menu` 下不能再挂 `menu`）。
   - `button` 的 `parent_id` **只能是某个 `menu` 的 ID**（不能挂在 `0` 或 `dir` 下），且 `code` 必须非空唯一、`path = ''`、`icon = ''`。
   - `menu` 与 `link` 的 `path` 必须非空；`menu.path` 必须与前端 `web/src/routes/_authenticated/` 路由路径严格一致，菜单 `icon` 必须在 `web/src/lib/icons.ts` 已注册。
   - 可选模块的菜单与按钮必须填写 `feature`（与契约 `x-feature` 一致，未知或未开启开关默认关闭）。
3. **标准租户套餐同步授权**：
   - 除显式定位为“企业版按需选配”的基座能力（如 `4200..4203` `files:storage:*` 虽为 `platform_only = FALSE`，但有意不加入默认标准套餐 `package_id = 1`，由平台按企业套餐按需勾选）外，所有新增基座或业务的非平台专属权限（`platform_only = FALSE`）插入 `sys_permission` 后，**必须同步插入标准套餐 `package_id = 1`**：
     ```sql
     INSERT INTO sys_tenant_package_permission (package_id, permission_id)
     SELECT 1, id FROM sys_permission WHERE id BETWEEN 10000 AND 10199 AND platform_only = FALSE;
     ```
   - 否则开启多租户时，标准套餐下的普通租户将无法看到该菜单或为角色分配该权限。
   - **已有自定义套餐不会自动获得新权限**：避免租户被动获得未采购的新功能，需由平台管理员按需手工授权（发版说明中须注明）。
4. **`.down.sql` 三表完整清理**：
   - 数据库不建物理外键，回滚新增权限种子时，`.down.sql` **必须按顺序清理全部 3 张关联表**，防止残留脏关联数据：
     ```sql
     DELETE FROM sys_role_permission WHERE permission_id BETWEEN 10000 AND 10199;
     DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 10000 AND 10199;
     DELETE FROM sys_permission WHERE id BETWEEN 10000 AND 10199;
     ```
