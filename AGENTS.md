# AGENTS.md — AI 协作规则

本仓库是一个 **RBAC 管理系统基座**：前后端分离、契约优先、后端可替换（当前参考实现为 Go）。
任何 AI / 开发者在修改代码前必须阅读本文件。

## 1. 仓库结构

```text
contracts/openapi.yaml        唯一接口契约（所有后端与前端以此为准）
db/migrations/postgres/       PostgreSQL 迁移（含种子数据）
db/migrations/mysql/          MySQL 迁移（与 postgres 目录一一对应，编号相同）
backends/go/                  Go 参考实现（gin + GORM）
web/                          前端（React 19 + Vite + TanStack Router + shadcn/ui）
docs/                         设计决策与说明
```

## 2. 不可违反的约定

1. **先改契约，再写代码。** 新增/修改接口必须先修改 `contracts/openapi.yaml`，
   每个需要鉴权的接口必须声明 `x-permission`（权限码）；只要求登录的接口声明 `x-permission: ""`；
   公开接口声明 `security: []`。
2. **统一响应体**：`{ code, message, data, requestId, errors? }`；`code=0` 为成功；
   错误码为 5 位 `HHHNN`，前 3 位等于 HTTP 状态码。新增错误码登记在契约 `x-error-codes` 中。
3. **ID 一律以字符串输出**（雪花 ID，避免 JS 精度丢失）。时间一律 UTC、ISO 8601。
4. **JSON 字段名 camelCase**；分页参数 `page`、`pageSize`；分页响应 `{ items, total, page, pageSize }`。
5. **多租户**：
   - 租户表都带 `tenant_id`；全局表（`sys_tenant`、`sys_tenant_package*`、`sys_permission`、`sys_dict_*`）不带。
   - 多租户关闭时，所有数据属于默认租户 `1`，代码路径不变。
   - 登录后租户只来自 JWT，禁止信任前端传入的租户标识。
6. **权限**：有效权限 = 用户启用角色的权限并集 ∩ 租户套餐权限；平台租户的 `super_admin` 角色拥有全部权限。
   菜单（`type=menu`）的 `code` 即该页面的列表权限；按钮（`type=button`）的 `code` 同时用于按钮显示与接口鉴权。
7. **数据库**：PostgreSQL 为主、MySQL 可切换。
   - 禁止在业务代码中写方言相关的原生 SQL；模糊查询用 `query.Like`。
   - 软删除列 `deleted_at BIGINT NOT NULL DEFAULT 0`（毫秒），唯一索引包含 `deleted_at`。
   - 状态字段 `status SMALLINT`：1 启用 / 2 停用。
   - **新增迁移必须同时提供 postgres 和 mysql 两个版本，编号一致。**

## 3. Go 后端约定（backends/go）

```text
cmd/server/            入口（serve / migrate）
internal/config/       配置（config.yaml + 环境变量覆盖）
internal/pkg/          与业务无关的工具：resp 响应体、errs 错误码、ctxkit 上下文、query 查询辅助、idgen 雪花 ID ...
internal/infra/        数据库、缓存
internal/model/        GORM 模型（与迁移 SQL 一一对应）
internal/middleware/   请求 ID、日志、恢复、认证、权限、审计
internal/service/      跨模块服务（权限计算、会话）
internal/module/<x>/   业务模块：handler.go（HTTP）+ service.go（业务）+ dto.go（请求/响应结构）
internal/router/       路由表：每条路由声明 Method、Path、OperationID、Perm，必须与契约一致
```

- **租户过滤是自动的**：GORM 回调会对含 `TenantID` 字段的模型自动追加 `tenant_id = 当前租户` 并在创建时自动填充。
  需要跨租户操作（仅平台功能）时使用 `ctxkit.WithTenant(ctx, id)` 或 `ctxkit.SkipTenant(ctx)`，并写明原因。
- **数据权限是显式的**：需要按部门过滤的列表查询使用 `Scopes(scope.Data(ctx, ...))`。
- 所有数据库访问必须 `db.WithContext(ctx)`（使用 `infra/db.From(ctx)`）。
- Handler 只负责解析参数与返回响应；业务规则写在 service；错误返回 `errs.*`。
- 路由表与契约的一致性由 `internal/router/contract_test.go` 校验，**新增接口后必须让该测试通过**。

## 4. 新增一个业务模块的步骤

1. 在 `contracts/openapi.yaml` 中新增路径、模型与 `x-permission`。
2. 在 `db/migrations/{postgres,mysql}/` 新增迁移：建表 + 插入菜单与按钮权限（`sys_permission`）。
3. Go：`internal/model/` 加模型，`internal/module/<x>/` 实现，`internal/router/` 注册路由。
4. 前端：`pnpm gen:api` 生成接口代码，在 `web/src/routes/_authenticated/<x>/` 新增页面，按钮用 `<Can perm="...">`。
5. 运行：`go test ./...`（含契约一致性测试）与 `pnpm build`。

## 5. 常用命令

```bash
# 后端
cd backends/go
go run ./cmd/server migrate up      # 执行迁移
go run ./cmd/server serve           # 启动服务（默认 :8080）
go test ./...                       # 测试（含契约一致性、集成测试）

# 前端
cd web
pnpm install && pnpm dev            # 开发
pnpm gen:api                        # 从契约生成接口代码
pnpm build
```

默认账号：租户编码留空（平台租户），`admin / admin123`。
