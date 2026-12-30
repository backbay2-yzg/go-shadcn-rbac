# AGENTS.md — RBAC 基座全局协作宪法

本仓库是一个 **RBAC 管理系统基座**：前后端分离、契约优先、双数据库等价、多租户可开关、后端可替换（当前参考实现为 Go）。
修改任何代码前必须遵守本文件及对应子目录的专项规则。

## 1. 仓库结构与分层规则导航

```text
contracts/openapi.yaml        唯一接口契约（所有后端与前端的唯一事实来源）
db/migrations/{postgres,mysql} 双数据库迁移与种子（同编号、同文件名、up/down 成对）
backends/go/                  Go 参考后端（Gin + GORM）
web/                          前端（React 19 + Vite + TanStack Router + shadcn/ui）
docs/decisions.md             架构决策记录（ADR）
docs/specs/                   现行活规格库（基线：core-rbac.md）
docs/changes/                 M/L 级迭代计划、设计、任务清单与归档（archive/）
.agents/skills/               按需加载的 6 个项目专属 Skills 与预检脚本
.agents/hooks.json            温和漂移提醒 Hooks（SessionStart / PreInvocation）
```

> **目录级规则按需必读（重要）**：AI 工具从当前工作目录（CWD）向上查找规则；当 CWD 为仓库根目录时，子目录 `AGENTS.md` **不会预加载**到初始上下文。在修改以下目录前，若对应规则尚未在上下文中，**必须先主动读取**：
> - 修改 `db/` 或迁移/权限种子前 → 先读 [db/AGENTS.md](db/AGENTS.md)
> - 修改 `backends/go/` 前 → 先读 [backends/go/AGENTS.md](backends/go/AGENTS.md)
> - 修改 `web/` 前 → 先读 [web/AGENTS.md](web/AGENTS.md)

## 2. 不可违反的 7 条架构铁律

1. **先改契约，再写代码**：新增或修改接口必须先改 `contracts/openapi.yaml`。非公开接口必须声明 `x-permission`（仅需登录写 `x-permission: ""`）；公开接口声明 `security: []`；受功能开关控制的接口声明 `x-feature`（未知或未开启开关默认关闭并返回 `40400`，`devtools` 仅在 `app.env=dev` 时可开启）；无需记录操作日志的写接口声明 `x-audit: false`。
2. **统一响应体与错误码**：固定 `{ code, message, data, requestId, errors? }`；`code = 0` 为成功；错误码为 5 位 `HHHNN`（前 3 位等于 HTTP 状态码），新增错误码必须登记在契约 `x-error-codes`。
3. **ID 与时间**：雪花 ID 一律以 `string` 输出（防 JS 精度丢失）；时间一律 UTC、ISO 8601。
4. **字段与分页**：JSON 字段统一 `camelCase`；分页参数 `page`、`pageSize`；分页响应 `{ items, total, page, pageSize }`。
5. **多租户硬隔离**：
   - 租户表带 `tenant_id`；全局表（`sys_tenant`、`sys_tenant_package*`、`sys_permission`、`sys_config`、`sys_job`、`sys_job_log`）不带。
   - `tenant.enabled = false` 时所有数据归属默认租户 `1`，业务代码零分支切换。
   - 登录后租户 ID 只取自 JWT，严禁信任前端传入的任何租户标识。
6. **功能权限与数据范围**：
   - 有效功能权限 = 用户启用角色权限并集 ∩ 当前租户可见权限（启用 + `feature` 开启 + 非平台排除 `platform_only` + 租户套餐授权）；平台租户 `super_admin` 拥有全部权限（`["*"]`），租户 `tenant_admin` 拥有该租户可见全部权限。
   - 菜单（`type=menu`）的 `code` 即列表权限，按钮（`type=button`）的 `code` 同时用于前端 `<Can perm="...">` 与后端接口鉴权。
   - 数据权限支持 5 级（`all` / `dept_and_child` / `dept` / `self` / `custom`），多角色取并集；Go 端在列表与单条加载中显式使用 `Scopes(perm.DataScope(ctx, "tbl.dept_id", "tbl.created_by"))`。
7. **双数据库等价**：PostgreSQL 15+ 为主、MySQL 8.0+ 可切换。禁止在业务代码写方言原生 SQL（模糊查询用 `query.Like`）；软删除列 `deleted_at BIGINT NOT NULL DEFAULT 0`（毫秒），软删表唯一索引必含 `deleted_at`；`status SMALLINT`（`1` 启用 / `2` 停用）；每次迁移必须成对提供 `postgres` 与 `mysql` 的 `.up.sql` 和 `.down.sql`。

## 3. 迭代分级（S / M / L）与 Skills 路由

| 级别 | 适用场景 | 文档留痕（`docs/`） | 最低验收要求 |
| :--- | :--- | :--- | :--- |
| **S 级** | 单端小修、文案/样式、单点 Bug（无表结构与契约变更） | 不建变更目录 | `preflight.mjs --strict` + 改动端快速校验（`go vet && go test` 或 `pnpm build && pnpm lint`） |
| **M 级** | 既有模块加字段、增改少量接口、单表增量迁移、业务规则调整 | `docs/changes/YYYY-MM-DD-<slug>/plan.md`；完成后移入 `docs/changes/archive/` | `preflight.mjs --strict` + 双端契约/构建/lint；含 SQL 迁移或认证/权限变更时追加内嵌 PG 集成测试 |
| **L 级** | 新增全栈业务模块、跨模块重构、基座演进、接入新语言后端（走 `rbac-derive-project`） | `docs/changes/YYYY-MM-DD-<slug>/{proposal,design,tasks}.md`；完成后更新 `docs/specs/<domain>.md` 并归档 | `preflight.mjs --strict` + Go `vet`/单测/内嵌 PG 集成测试 + Web `gen:api`/`build`/`lint`/相关 `vitest` |

> 默认 `go test ./...` 会**跳过** `test/integration/`（未设置 `RBAC_TEST_EMBEDDED_PG=1` 或 `RBAC_TEST_DRIVER/RBAC_TEST_DSN` 时仅打印 skip）；要求集成测试时必须按 `rbac-verify` 显式开启，不得以默认 `go test` 结果代替。

### 专属 Skills 触发路由（`.agents/skills/`）

- `rbac-iterate`：多步需求/缺陷迭代总控、S/M/L 分级判定、创建或恢复 `docs/changes/` 任务进度。
- `rbac-new-module`：从零新增完整全栈业务模块（契约 → 双库迁移与权限种子 → Go 模块 → 前端页面 → 全量验收）。
- `rbac-contract-migration`：演进 `contracts/openapi.yaml`、编写 PG/MySQL 成对迁移及 `sys_permission` 种子。
- `rbac-frontend-page`：开发 `web/` 列表/弹窗页面、Pro 组件组装、路由守卫、`<Can>` 与 `src/api/` 对接。
- `rbac-verify`：运行 `preflight.mjs` 静态预检与 S/M/L 分层验收套件。
- `rbac-derive-project`：从本基座克隆派生新业务仓库，或在 `backends/<lang>/` 接入其他语言后端。

### Superpowers 协同与落盘路径覆盖规则

- 若当前环境可用 Skills 中安装了 `superpowers` 插件，在 L 级需求探索、复杂计划拆解或疑难问题排查时，可结合其 brainstorming / systematic-debugging / verification 工程纪律；若未安装则由本仓库 `.agents/skills/` 独立完整闭环。
- **路径强制覆盖**：所有迭代提案、实施计划与领域规格文档**一律落盘到 `docs/changes/YYYY-MM-DD-<slug>/` 与 `docs/specs/`**，严禁写入 `docs/superpowers/`。

## 4. 常用命令与提交规范

```bash
# 静态预检（跨平台 Node 22+，不依赖 make；收尾验收加 --strict）
node .agents/skills/rbac-verify/scripts/preflight.mjs --strict

# Go 后端（详见 backends/go/AGENTS.md）
cd backends/go && go vet ./... && go test -count=1 ./...

# 前端（详见 web/AGENTS.md）
cd web && pnpm gen:api && pnpm build && pnpm lint
```

- **默认登录账号**：租户编码留空（平台租户 `1`），`admin / admin123`。
- **Git 提交规范**：遵循 Conventional Commits（如 `feat(go): ...`、`feat(web): ...`、`fix(db): ...`、`docs(specs): ...`）。
