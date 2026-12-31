# 5.1 手把手实战：从零新增一个完整业务模块（工单管理）

> **一句话看懂**：学会给基座加一个全新业务模块，你就真正毕业了！本篇以新增一个 **「工单管理（`ticket`）」** 业务模块为例，严格按本基座的 **「契约优先 5 步法」**，带你看清从接口合同 → 双库建表与权限种子 → Go 后端 → React 前端 → 全链路验收的每一步。

::: tip 先看懂手工流程，再用神器提速！
强烈建议先通读本篇理解底层原理，日常实际开发中可以直接用下一篇的 [5.2 Codegen Studio 全栈代码生成](/development/02-codegen-studio) 10 秒一键生成下面全部骨架代码！
:::

---

## 0. 新增全栈业务模块的 5 步黄金流程

```mermaid
flowchart LR
    S1["步骤 1：改契约<br/>contracts/openapi.yaml<br/>声明路径/Schema/x-permission"] --> S2["步骤 2：双库迁移与种子<br/>db/migrations/{pg,mysql}/<br/>建表 + 10000+权限 + 套餐1授权"]
    S2 --> S3["步骤 3：写 Go 后端<br/>model -> module/ticket<br/>-> router.go -> 集成测试"]
    S3 --> S4["步骤 4：写 React 前端<br/>pnpm gen:api -> api/types<br/>-> features + routes + i18n"]
    S4 --> S5["步骤 5：全量验收<br/>preflight --strict<br/>Go test + Web build/lint"]
```

---

## 步骤 0：动手前先跑一次静态预检（拿下一个迁移号与权限号段）

```bash
node .agents/skills/rbac-verify/scripts/preflight.mjs
```

预检脚本会自动告诉你两个最关键的编号（绝不会撞车）：
- **下一个迁移号**：例如 `000027`
- **下一个可用业务权限 ID 段**：基座保留 `1000..9999`，你的第一个业务模块从 **`10000`** 开始（目录 `10000`、工单列表菜单 `10100`、按钮 `10101..10104`）。

---

## 步骤 1：先改接口契约（`contracts/openapi.yaml`）

在 `contracts/openapi.yaml` 中：
1. 在 `tags:` 新增 `ticket`；
2. 在 `paths:` 登记 5 个标准 CRUD 路径（`GET/POST /biz/tickets`、`GET/PUT/DELETE /biz/tickets/{id}`），**每个接口必写 `operationId` 与 `x-permission`**（如 `biz:ticket:list`、`biz:ticket:create`）；
3. 在 `components.schemas:` 定义 `TicketItem`、`CreateTicketRequest`、`UpdateTicketRequest`（所有雪花 ID 用 `type: string`，字段用 `camelCase`）。

---

## 步骤 2：编写 PostgreSQL & MySQL 成对迁移（4 个文件）

同时创建以下 4 个文件（同编号、同文件名）：
- `db/migrations/postgres/000027_add_ticket.up.sql` & `.down.sql`
- `db/migrations/mysql/000027_add_ticket.up.sql` & `.down.sql`

::: code-group
```sql [postgres/000027_add_ticket.up.sql（核心片段）]
CREATE TABLE biz_ticket (
    id         BIGINT PRIMARY KEY,
    tenant_id  BIGINT NOT NULL,
    dept_id    BIGINT NOT NULL DEFAULT 0,
    code       VARCHAR(64) NOT NULL,
    title      VARCHAR(128) NOT NULL,
    status     SMALLINT NOT NULL DEFAULT 1,
    remark     VARCHAR(500) NOT NULL DEFAULT '',
    created_by BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at BIGINT NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uk_biz_ticket_code ON biz_ticket (tenant_id, code, deleted_at);
CREATE INDEX idx_biz_ticket_tenant_dept ON biz_ticket (tenant_id, dept_id);

-- 1. 写入 10000+ 业务权限树（目录 10000 -> 菜单 10100 -> 按钮 10101..10103）
INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status)
VALUES
  (10000, 0,     'dir',    '工单中心', 'menu.biz._self',    '',                  '/biz',         'Ticket', 50, TRUE, TRUE, FALSE, '', 1),
  (10100, 10000, 'menu',   '工单管理', 'menu.biz.tickets',  'biz:ticket:list',   '/biz/tickets', 'Ticket', 1,  TRUE, TRUE, FALSE, '', 1),
  (10101, 10100, 'button', '新增工单', 'perm.biz.ticket.c', 'biz:ticket:create', '',             '',       1,  TRUE, TRUE, FALSE, '', 1),
  (10102, 10100, 'button', '编辑工单', 'perm.biz.ticket.u', 'biz:ticket:update', '',             '',       2,  TRUE, TRUE, FALSE, '', 1),
  (10103, 10100, 'button', '删除工单', 'perm.biz.ticket.d', 'biz:ticket:delete', '',             '',       3,  TRUE, TRUE, FALSE, '', 1);

-- 2. 必须同步授权给标准租户套餐 package_id = 1（否则多租户下普通租户看不见！）
INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id BETWEEN 10000 AND 10199 AND platform_only = FALSE;
```

```sql [postgres/000027_add_ticket.down.sql（三表完整清理）]
DELETE FROM sys_role_permission WHERE permission_id BETWEEN 10000 AND 10199;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 10000 AND 10199;
DELETE FROM sys_permission WHERE id BETWEEN 10000 AND 10199;
DROP TABLE IF EXISTS biz_ticket;
```

```sql [mysql/000027_add_ticket.up.sql（方言差异要点）]
CREATE TABLE biz_ticket (
    id         BIGINT NOT NULL PRIMARY KEY,
    tenant_id  BIGINT NOT NULL,
    dept_id    BIGINT NOT NULL DEFAULT 0,
    code       VARCHAR(64) NOT NULL,
    title      VARCHAR(128) NOT NULL,
    status     SMALLINT NOT NULL DEFAULT 1,
    remark     VARCHAR(500) NOT NULL DEFAULT '',
    created_by BIGINT NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at BIGINT NOT NULL DEFAULT 0,
    UNIQUE KEY uk_biz_ticket_code (tenant_id, code, deleted_at),
    KEY idx_biz_ticket_tenant_dept (tenant_id, dept_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- 权限种子 INSERT 与 PG 完全一致（MySQL DML 也支持 TRUE/FALSE）
```
:::

---

## 步骤 3：编写 Go 后端（Model → Module → Router）

1. **定义模型（`backends/go/internal/model/models.go`）**：嵌入 `Base`、`SoftDelete`、`TenantScoped`，自带 `DeptID` 与 `CreatedBy`。
2. **创建模块三件套（`backends/go/internal/module/ticket/`）**：
   - `dto.go`：定义 `ListQuery`（嵌 `query.PageQuery`）、`CreateReq`、`UpdateReq`、`Item`；
   - `service.go`：
     - `List` 与单条 `load(ctx, id)` 同步挂 **`.Scopes(perm.DataScope(ctx, "biz_ticket.dept_id", "biz_ticket.created_by"))`**；
     - 模糊查询用 **`query.Like(q.Keyword, "code", "title")`**；
     - 更新零值字段用 **`Updates(map[string]any{...})`**；
     - 创建记录时自动填入 `CreatedBy: ctxkit.UserID(ctx)` 与默认 `DeptID`。
   - `handler.go`：用 `httpx.PageQuery` / `httpx.JSON` / `httpx.Page` / `httpx.Created` / `httpx.Done` 极简转发。
3. **注册路由（`backends/go/internal/router/router.go`）**：将 5 条路由连同 `OperationID` 和 `Perm` 登记到唯一路由表，立刻跑 `go test ./internal/router` 验证 6 维契约 100% 匹配！

---

## 步骤 4：编写 React 19 前端（生成类型 → 封装 API → Pro 页面 → 路由与双语）

1. **一键生成契约类型**：
   ```bash
   cd web && pnpm gen:api
   ```
2. **导出类型与 API**：
   - `web/src/api/types.ts`：从 `components['schemas']` 导出 `TicketItem`、`CreateTicketRequest`；
   - `web/src/api/index.ts`：添加 `ticketApi`（方法名严格等于 `operationId`）。
3. **注册图标与双语文案**：
   - 确保菜单使用的 Lucide 图标（如 `Ticket`）已在 `web/src/lib/icons.ts` 的 `iconRegistry` 中注册；
   - 在 `web/src/i18n/locales/zh-CN.ts` 与 `en-US.ts` 同步补充菜单名、表头、按钮、表单提示的双语文案！
4. **用 Pro 组件拼页面**：
   - 页面放 `web/src/features/biz/tickets/index.tsx`（组合 `PageHeader` + `FilterBar` + `DataTable` + `FormDialog` + `<Can perm="biz:ticket:create">`）；
   - 路由壳放 `web/src/routes/_authenticated/biz/tickets.tsx`（路径必须与 `sys_permission.path` `/biz/tickets` 一模一样，否则会被 403 守卫拦截！）。
5. **刷新路由树**：运行 `pnpm gen:routes` 或 `pnpm build`。

---

## 步骤 5：全量验收清单

```bash
# 1. 静态预检（检查迁移成对、权限 ID 段、契约与前端类型同步、禁 .Table()）
node .agents/skills/rbac-verify/scripts/preflight.mjs --strict

# 2. Go 静态检查 + 单测 + 内嵌 PG 端到端集成测试
cd backends/go && go vet ./... && go test -count=1 ./...
# PowerShell 加测集成测试:
# $env:RBAC_TEST_EMBEDDED_PG="1"; go test -v -count=1 ./test/integration/

# 3. 前端构建 + Lint + 格式检查
cd web && pnpm build && pnpm lint && pnpm format:check
```

全部变绿后，重启服务刷新浏览器，侧边栏立刻多出「工单中心 → 工单管理」，自带多租户硬隔离、5 级数据权限、中英双语、审计日志与按钮级控制！

---

觉得手工写 5 步还有点累？下一篇带你认识本基座自带的“10 秒自动写完上述全部文件”的核武器：[5.2 Codegen Studio 全栈代码生成](/development/02-codegen-studio)！
