# backends/go/AGENTS.md — Go 后端专项规则

本文件约束 `backends/go/`（Gin + GORM）的开发细节。全局架构铁律见根目录 [AGENTS.md](../../AGENTS.md)。

## 1. 目录职责与模块范式

```text
cmd/server/             服务与迁移入口（serve / migrate）
cmd/devpg/              本地零依赖内嵌 PostgreSQL（开发用）
internal/app/           依赖容器 *app.App（Cfg, Cache, JWT, Captcha, Features, Tenants, Configs, Perm, Session, SSE, APILogs, OperLogs；数据库统一走 db.From(ctx)）
internal/model/         GORM 模型（与 db/migrations 一一对应）
internal/middleware/    RequestID, Trace, Locale, Metrics, Logger, Recovery, CORS, IPBlacklist, RateLimit, APIAccessLog, Feature, Auth, Audit, TenantGuard, Permission, PasswordGuard, MFAGuard
internal/service/       跨模块核心服务：apilog（异步 API/操作日志写入）、configsvc（动态参数与密码策略）、featuresvc（通用功能开关，未知默认关闭）、perm（权限快照与 DataScope）、session（会话轮换与吊销）、sse（站内信 SSE 推送）、tenantsvc（租户解析与配额锁）
internal/module/<x>/    业务模块：标准三件套 dto.go + service.go + handler.go（以 internal/module/role/ 为基准范式；轻量模块如 dept/dict/monitor/permission 可合并为单文件 <x>.go）
internal/router/        唯一路由注册表 router.go + 契约一致性测试 contract_test.go
```

- **职责边界**：`Handler` 只用 `httpx.*` 绑定与响应；业务校验、事务与缓存失效写在 `Service`，异常统一返回 `errs.*`。
- **`Routes(nil)` 空指针陷阱**：`TestRoutesMatchContract` 以 `a == nil` 调用 `Routes(nil)`，**`NewHandler(a)` / `NewService(a)` 内严禁解引用 `a`**，仅保存指针并在请求期访问。

## 2. 模型基类、多租户回调与 GORM 避坑

- **模型嵌入**：带 `created_at`/`updated_at` 的业务表嵌入 `model.Base`（自动雪花 `types.ID`），无 `updated_at` 的日志与会话表嵌入 `model.IDField`（自动雪花 `types.ID`）；软删除嵌入 `model.SoftDelete`（毫秒时间戳，`0` 为未删）；**租户表必嵌 `model.TenantScoped`**，全局表不嵌。
- **上下文取库**：一律用 `db.From(ctx)`（事务用 `db.Tx(ctx, func(tx *gorm.DB) error { ... })`）。
- **禁止 `db.Table("...")`**：`tenant_plugin.go` 依赖 `tx.Statement.Schema` 识别 `TenantID`，任意 `Schema == nil && Table != ""` 且未 `ctxkit.SkipTenant(ctx)` 的调用均报错 `db.ErrTenantMissing`（失败关闭）。一律通过 `.Model(&model.X{})` 或模型结构体操作。
- **`db.ErrTenantMissing`**：公开接口或异步 goroutine 访问租户表须先 `ctxkit.WithTenant(context.Background(), tid)`；平台跨租户查询显式用 `ctxkit.WithTenant` 或 `ctxkit.SkipTenant` 并注释原因。
- **零值更新与非 `nil` 切片**：更新含 `0`/`""`/`false` 字段必须用 `.Model(&model.X{}).Where("id = ?", id).Updates(map[string]any{...})`（严禁结构体 `Updates`）；DTO 切片与非分页返回值初始化为 `[]T{}` 避免输出 `null`。

## 3. 数据权限（`perm.DataScope`）

- 真实签名（`internal/service/perm/datascope.go`）：
  ```go
  perm.DataScope(ctx context.Context, deptColumn, ownerColumn string) func(*gorm.DB) *gorm.DB
  ```
- **列名必须带表名前缀**：业务表统一传 `"biz_xxx.dept_id"`、`"biz_xxx.created_by"`（创建记录时必须写入 `CreatedBy: ctxkit.UserID(ctx)`；注意 `sys_user` 自身传 `"sys_user.id"`；若 `ownerColumn == ""`，`self` 范围会退化为 `1 = 0`）。
- **列表与单条加载同步生效**：凡启用数据权限的资源，**必须在 `List` 和 `load(ctx, id)`（供 `Get`/`Update`/`Delete` 调用）中同时追加 `.Scopes(perm.DataScope(...))`**，使越权 ID 统一返回 `40400`。

## 4. 标准工具包与参数校验

- **`httpx` / `csvx`**：绑定用 `httpx.PageQuery[ListQuery](c)`、`httpx.Query[Q](c)`、`httpx.JSON[Req](c)`、`httpx.ID(c)`；响应用 `httpx.Page(c, q.PageQuery, items, total, err)`、`httpx.Data(c, out, err)`、`httpx.Created(c, id, err)`、`httpx.Done(c, err)`；CSV 导出统一使用 `csvx.Encode` + `httpx.CSV`。
- **`query`**：`ListQuery` 内嵌 `query.PageQuery`；条件组装优先用 `query.Like(q.Keyword, "code", "name")`（自动适配 PG `ILIKE` 与 MySQL `LIKE` 并转义通配符）、`query.Eq("status", q.Status)`、`query.Paginate(q.PageQuery)`。
- **`validate` 自定义标签与复用函数**：除标准 `binding:"required,max=64,oneof=1 2"` 外，`internal/pkg/validate` 注册了 `code`（`^[a-zA-Z][a-zA-Z0-9_]*$`）、`lowercode`（`^[a-z][a-z0-9_]*$`）、`slug`（`^[a-z][a-z0-9-]*$`）、`phone`（宽松国际电话格式，支持 E.164，禁止写死中国大陆号段；Service 层可直接复用 `validate.IsValidPhone`）与 `locale`（空或受支持语言 `zh-CN`/`en-US`）。校验与错误消息按 `Accept-Language`（经 `middleware.Locale()` 与 `internal/pkg/i18n`）输出中英文 `40000` `FieldError`。
- **共享业务辅助**：目标用户防越权 `perm.GuardTargetUsers`；密码策略 `configsvc.PasswordPolicy(ctx)`；账号配额事务锁 `tenantsvc.CheckAndLockUserQuotaTx(ctx, tx, tid)`（`bcrypt` 后加锁）；整租户会话吊销 `session.RevokeTenant(ctx, tenantID, sseHub)`。
- **`errs`**：业务拦截用 `errs.Biz("...")`（`40001`）、字段错误用 `errs.Validation(errs.FieldError{Field, Message})`（`40000`）、未找到用 `errs.NotFound("角色")`（`40400`）、唯一冲突用 `errs.Conflict("编码 %s 已存在", code)`（`40900`）。

## 5. 权限缓存失效与会话吊销（精确调用）

修改权限关联关系后必须同步失效缓存或吊销会话：
- `s.app.Perm.BumpCurrent(ctx)`（无返回值）：当前租户角色/角色权限/数据范围、用户角色/状态、**部门层级（影响 `ancestors` 与 `DataDeptIDs`）**变更后调用。
- `s.app.Perm.BumpTenant(ctx, tenantID)`（无返回值）：平台修改指定租户套餐后调用。
- `s.app.Perm.BumpPackage(ctx, packageID) error`：更新租户套餐权限或状态后调用。
- `s.app.Perm.BumpAll(ctx) error`：增删改全局 `sys_permission` 后调用。
- `s.app.Tenants.Invalidate(ctx, tenantID)`：修改或删除 `sys_tenant` 后调用。
- `s.app.Session.RevokeUser(ctx, userID, exceptSessionID) error`：停用/删除用户或重置密码传 `0`；本人改密传当前 `id.SessionID`。
- `s.app.Session.RevokeTenant(ctx, tenantID, sseHub) error`：停用/删除/到期租户时批量吊销该租户会话并推送 SSE 下线事件。

## 6. 路由契约护栏与测试命令

- 受保护路由中间件顺序固定为：`Feature -> Auth -> [Audit (非 GET 且 !NoAudit)] -> TenantGuard -> Permission -> PasswordGuard -> MFAGuard -> [DemoGuard (非 GET)] -> Handler`。
- 新增/修改路由必须在 `internal/router/router.go` 登记并通过 `TestRoutesMatchContract`（校验 `Method+Path`、`OperationID`、`Public`/`security: []`、`Perm`/`x-permission`、`Feature`/`x-feature`、`NoAudit`/`x-audit: false`）。派生裁剪或多语言后端可在 `contract_test.go` 的 `unsupportedFeatures` 中显式声明未实现的可选 `x-feature` 模块（跳过一一对应校验，运行时须由 `NoRoute` 返回 `404 / 40400`）。
- **常用测试命令（兼容 Windows `pwsh` 与 Bash）**：
  ```powershell
  # 静态检查 + 单元测试（含契约一致性与迁移成对测试）
  go vet ./...; go test -count=1 ./...

  # 内嵌 PG 全链路集成测试（PowerShell / pwsh）
  $env:RBAC_TEST_EMBEDDED_PG="1"; go test -v -count=1 ./test/integration/; Remove-Item Env:RBAC_TEST_EMBEDDED_PG -ErrorAction SilentlyContinue
  ```
  ```bash
  # 内嵌 PG 全链路集成测试（Bash / CI）
  RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/
  ```
  > 若首次下载内嵌 PG 二进制超时，可额外设置环境变量 `RBAC_TEST_PG_REPO=https://maven.aliyun.com/repository/public`。
