# backends/go/AGENTS.md — Go 后端专项规则

本文件约束 `backends/go/`（Gin + GORM）的开发细节。全局架构铁律见根目录 [AGENTS.md](../../AGENTS.md)。

## 1. 目录职责与模块范式

```text
cmd/server/             服务与迁移入口（serve / migrate）
cmd/devpg/              本地零依赖内嵌 PostgreSQL（开发用）
internal/app/           依赖容器 *app.App（Cfg, Cache, JWT, Tenants, Perm, Session；数据库统一走 db.From(ctx)）
internal/model/         GORM 模型（与 db/migrations 一一对应）
internal/middleware/    RequestID, Recovery, Logger, CORS, Feature, Auth, Audit, TenantGuard, Permission
internal/service/       跨模块核心服务：perm（权限快照与 DataScope）、session（会话轮换）、tenantsvc
internal/module/<x>/    业务模块：标准三件套 dto.go + service.go + handler.go（以 internal/module/role/ 为基准范式；轻量模块如 dept/dict/monitor/permission 可合并为单文件 <x>.go）
internal/router/        唯一路由注册表 router.go + 契约一致性测试 contract_test.go
```

- **职责边界**：`Handler` 只通过 `httpx.*` 绑定参数与写出响应；所有业务校验、事务、缓存失效写在 `Service`，业务异常统一返回 `errs.*`。
- **`Routes(nil)` 空指针致命陷阱**：`TestRoutesMatchContract` 会调用 `Routes(nil)`，即在 `a == nil` 的情况下执行所有 `NewHandler(a)` 与 `NewService(a)`。**构造函数内严禁解引用 `a`（如访问 `a.Cfg`、`a.Cache`、`a.Perm`）**，只能保存 `&Service{app: a}` 并在请求执行期访问。

## 2. 模型基类、多租户回调与 GORM 避坑

- **模型嵌入**：主键与时间戳嵌入 `model.Base`（`BeforeCreate` 自动生成雪花 `types.ID`）；软删除嵌入 `model.SoftDelete`（毫秒时间戳，`0` 为未删）；**租户表必须嵌入 `model.TenantScoped`**，全局表不嵌入。
- **上下文取库**：一律使用 `db.From(ctx)`（事务使用 `db.Tx(ctx, func(tx *gorm.DB) error { ... })`）。
- **禁止 `db.Table("...")`**：`internal/infra/db/tenant_plugin.go` 依赖 `tx.Statement.Schema` 识别 `TenantID` 字段。直接调用 `db.Table("...")` 会使 `Schema == nil`，**静默绕过租户过滤与自动填充**！必须通过 `.Model(&model.X{})` 或传入结构体操作数据库。
- **`db.ErrTenantMissing`**：在无租户身份的 `ctx`（如公开接口、异步 goroutine）中访问 `TenantScoped` 模型会直接报错 `db.ErrTenantMissing`。异步任务必须用 `ctxkit.WithTenant(context.Background(), tid)`；平台级跨租户查询必须显式使用 `ctxkit.WithTenant(ctx, tid)` 或 `ctxkit.SkipTenant(ctx)` 并注释原因。
- **零值更新陷阱**：更新可能包含 `0`、`""`、`false` 的字段时，必须用 `.Model(&model.X{}).Where("id = ?", id).Updates(map[string]any{...})`，严禁用结构体 `Updates(&model.X{...})`。
- **非 `nil` 切片**：DTO 中的切片字段及非分页接口返回的切片必须初始化为 `[]T{}`（非 `nil`），保证 JSON 输出 `[]` 而非 `null`（分页顶层 `items` 由 `httpx.Page` / `resp.PageOf` 自动兜底）。

## 3. 数据权限（`perm.DataScope`）

- 真实签名（`internal/service/perm/datascope.go`）：
  ```go
  perm.DataScope(ctx context.Context, deptColumn, ownerColumn string) func(*gorm.DB) *gorm.DB
  ```
- **列名必须带表名前缀**：业务表统一传 `"biz_xxx.dept_id"`、`"biz_xxx.created_by"`（创建记录时必须写入 `CreatedBy: ctxkit.UserID(ctx)`；注意 `sys_user` 自身传 `"sys_user.id"`；若 `ownerColumn == ""`，`self` 范围会退化为 `1 = 0`）。
- **列表与单条加载同步生效**：凡启用数据权限的资源，**必须在 `List` 和 `load(ctx, id)`（供 `Get`/`Update`/`Delete` 调用）中同时追加 `.Scopes(perm.DataScope(...))`**，使越权 ID 统一返回 `40400`。

## 4. 标准工具包与参数校验

- **`httpx`**：绑定用 `httpx.PageQuery[ListQuery](c)`、`httpx.Query[Q](c)`、`httpx.JSON[Req](c)`、`httpx.ID(c)`；响应用 `httpx.Page(c, q.PageQuery, items, total, err)`、`httpx.Data(c, out, err)`、`httpx.Created(c, id, err)`、`httpx.Done(c, err)`。
- **`query`**：`ListQuery` 内嵌 `query.PageQuery`；条件组装优先用 `query.Like(q.Keyword, "code", "name")`（自动适配 PG `ILIKE` 与 MySQL `LIKE` 并转义通配符）、`query.Eq("status", q.Status)`、`query.Paginate(q.PageQuery)`。
- **`validate` 自定义标签**：除标准 `binding:"required,max=64,oneof=1 2"` 外，`internal/pkg/validate` 注册了 `code`（`^[a-zA-Z][a-zA-Z0-9_]*$`）、`lowercode`（`^[a-z][a-z0-9_]*$`）、`slug`（`^[a-z][a-z0-9-]*$`）。校验失败自动按 `json`/`form`/`uri` camelCase 字段名输出 `40000` `FieldError`。
- **`errs`**：业务拦截用 `errs.Biz("...")`（`40001`）、字段错误用 `errs.Validation(errs.FieldError{Field, Message})`（`40000`）、未找到用 `errs.NotFound("角色")`（`40400`）、唯一冲突用 `errs.Conflict("编码 %s 已存在", code)`（`40900`）。

## 5. 权限缓存失效与会话吊销（精确调用）

修改权限关联关系后必须同步失效缓存或吊销会话：
- `s.app.Perm.BumpCurrent(ctx)`（无返回值）：当前租户角色/角色权限/数据范围、用户角色/状态、**部门层级（影响 `ancestors` 与 `DataDeptIDs`）**变更后调用。
- `s.app.Perm.BumpTenant(ctx, tenantID)`（无返回值）：平台修改指定租户套餐后调用。
- `s.app.Perm.BumpPackage(ctx, packageID) error`：更新租户套餐权限或状态后调用。
- `s.app.Perm.BumpAll(ctx) error`：增删改全局 `sys_permission` 后调用。
- `s.app.Tenants.Invalidate(ctx, tenantID)`：修改或删除 `sys_tenant` 后调用。
- `s.app.Session.RevokeUser(ctx, userID, exceptSessionID) error`：停用/删除用户或重置密码传 `0`；本人改密传当前 `id.SessionID`。

## 6. 路由契约护栏与测试命令

- 受保护路由中间件顺序固定为：`Feature -> Auth -> [Audit (非 GET 且 !NoAudit)] -> TenantGuard -> Permission -> Handler`。
- 新增/修改路由必须在 `internal/router/router.go` 登记并通过 `TestRoutesMatchContract`（校验 `Method+Path`、`OperationID`、`Public`/`security: []`、`Perm`/`x-permission`、`Feature`/`x-feature`、`NoAudit`/`x-audit: false`）。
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
