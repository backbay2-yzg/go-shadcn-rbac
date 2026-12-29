# RBAC 基座核心活规格（Core RBAC Specification）

本文档记录 `d:\rabc管理系统` 基座当前的真实架构边界、数据模型、认证会话协议、多租户与套餐机制、功能/数据权限模型及自动化一致性护栏。任何新增业务模块或替换语言后端（`backends/<lang>/`）均须严格对齐本规格。

---

## 1. 系统边界与模块全景

### 1.1 分层架构

- **唯一接口契约**：[contracts/openapi.yaml](../../contracts/openapi.yaml)（OpenAPI 3.1.0，基础路径 `/api/v1`，当前共 9 个 Tag、61 个接口 / 39 个路径）。
- **数据库迁移**：[db/migrations/postgres/](../../db/migrations/postgres/)（主库 PG 15+）与 [db/migrations/mysql/](../../db/migrations/mysql/)（可选 MySQL 8.0+），同编号成对维护。
- **参考后端**：`backends/go/`（Go + Gin + GORM，模块名 `rbac/server`，支持内存缓存与 Redis 缓存无缝切换，Redis 键统一前缀 `rbac:`）。
- **管理前端**：`web/`（React 19 + Vite + TanStack Router + TanStack Query + Zustand + shadcn/ui，支持动态侧边栏、多标签页保持与命令面板搜索）。

### 1.2 核心数据表清单（共 15 张表）

| 分类 | 表名 | GORM 模型 | 软删除 | 核心职责与唯一约束 |
| :--- | :--- | :--- | :--- | :--- |
| **全局表** | `sys_tenant_package` | `model.TenantPackage` | 是 | 租户功能套餐；`uk_tenant_package_name (name, deleted_at)` |
| **全局表** | `sys_tenant_package_permission` | `model.TenantPackagePermission` | 否 | 套餐-权限多对多关联；复合主键 `(package_id, permission_id)` |
| **全局表** | `sys_tenant` | `model.Tenant` | 是 | 租户主体（平台租户固定 `id=1, code='platform'`）；`uk_tenant_code (code, deleted_at)` |
| **全局表** | `sys_permission` | `model.Permission` | 是 | 全局菜单与按钮树（`dir`/`menu`/`link`/`button`，含 `platform_only` 与 `feature`） |
| **全局表** | `sys_dict_type` | `model.DictType` | 是 | 全局字典类型；`uk_dict_type_code (code, deleted_at)` |
| **全局表** | `sys_dict_data` | `model.DictData` | 是 | 全局字典项；`uk_dict_data_value (type_code, value, deleted_at)` |
| **租户表** | `sys_dept` | `model.Dept` | 是 | 部门树（含 `ancestors` 物化路径，如 `0,100,101`） |
| **租户表** | `sys_user` | `model.User` | 是 | 租户用户；`uk_user_username (tenant_id, username, deleted_at)` |
| **租户表** | `sys_role` | `model.Role` | 是 | 租户角色（含 `data_scope`、`builtin`）；`uk_role_code (tenant_id, code, deleted_at)` |
| **租户表** | `sys_user_role` | `model.UserRole` | 否 | 用户-角色关联；复合主键 `(user_id, role_id)`，带 `tenant_id` |
| **租户表** | `sys_role_permission` | `model.RolePermission` | 否 | 角色-权限关联；复合主键 `(role_id, permission_id)`，带 `tenant_id` |
| **租户表** | `sys_role_dept` | `model.RoleDept` | 否 | 自定义数据范围（`custom`）关联部门；复合主键 `(role_id, dept_id)`，带 `tenant_id` |
| **租户表** | `sys_user_session` | `model.UserSession` | 否 | 在线会话与刷新令牌 SHA-256 摘要；`uk_session_refresh (refresh_token_hash)` |
| **租户表** | `sys_login_log` | `model.LoginLog` | 否 | 登录审计日志（成功 `status=1` / 失败 `status=2`） |
| **租户表** | `sys_operation_log` | `model.OperationLog` | 否 | 写操作审计日志（异步落库，含脱敏请求体与业务错误码） |

### 1.3 接口模块矩阵

| Tag | 路由前缀 | 鉴权与特性控制 | 说明 |
| :--- | :--- | :--- | :--- |
| `public` | `/health`, `/public/*` | `security: []`（公开） | 健康检查、公开启动配置（`appName`/`tenantEnabled`）、登录前租户识别 |
| `auth` | `/auth/*` | 登录/刷新公开；其余仅需登录（`x-permission: ""`） | 登录、刷新轮换、登出、`/auth/me`、`/auth/menus`、个人资料与改密 |
| `user` | `/system/users*` | `system:user:{list,query,create,update,delete,resetPwd}` | 用户 CRUD、状态启停、重置密码（接入 `DataScope`） |
| `role` | `/system/roles*` | `system:role:{list,query,create,update,delete,assign}`；`/options` 仅登录 | 角色 CRUD、功能权限分配、5 级数据范围配置 |
| `permission` | `/system/permissions*` | `system:menu:{list,create,update,delete}`；`/options` 仅登录 | 全局菜单/按钮树管理（仅平台可见菜单，但 `/options` 返回当前租户可分配树） |
| `dept` | `/system/depts*` | `system:dept:{list,create,update,delete}`；`/options` 仅登录 | 部门树 CRUD 与物化路径 `ancestors` 级联维护 |
| `dict` | `/system/dict-*`, `/system/dicts/:typeCode` | 管理端 `system:dict:{list,create,update,delete}`；按编码取项仅登录 | 全局字典类型与字典数据管理 |
| `monitor` | `/monitor/*` | `monitor:online:{list,kick}`, `monitor:loginLog:list`, `monitor:operLog:list` | 在线会话列表与强踢、登录日志、操作日志 |
| `tenant` | `/tenant/*` | `tenant:tenant:*`, `tenant:package:*` + `x-feature: tenant` | 平台级租户 CRUD（创建时自动初始化管理员与角色）与租户套餐管理 |

---

## 2. 统一协议与业务错误码契约

- **信封结构**：所有 HTTP 响应（包括 `404` 未知 API 路由与 `500` panic 恢复）均返回 `{ code, message, data, requestId, errors? }`。
- **类型契约**：所有雪花主键/外键在 JSON 中序列化为 `string`（Go `types.ID`）；所有时间为 UTC ISO 8601；分页查询默认 `page=1, pageSize=20`（最大 `200`），响应固定 `{ items: [], total, page, pageSize }`（空列表必为 `[]` 而非 `null`）。

| 业务码 | HTTP | Go 常量 | 触发条件与前端行为 |
| :--- | :--- | :--- | :--- |
| `0` | 200 | — | 成功（含新增 `Created` 均统一返回 HTTP `200`）；前端 `request<T>` 自动解包返回 `data` |
| `40000` | 400 | `errs.ErrValidation` | 参数校验失败，附 `errors: [{ field, message }]`；前端 `handleServerError(e, form)` 自动回填表单字段 |
| `40001` | 400 | `errs.ErrBusiness` | 业务规则不满足（如删除已分配用户的角色、停用内置角色） |
| `40100` | 401 | `errs.ErrUnauthorized` | 未携带 Bearer Token、签名无效或格式错误 → 前端清空令牌并跳登录页 |
| `40101` | 401 | `errs.ErrTokenExpired` | Access Token 已过期 → **前端拦截器自动单飞调用 `/auth/refresh` 并无感重放原请求** |
| `40102` | 401 | `errs.ErrSessionInvalid` | 会话被吊销/强踢、Refresh Token 失效或并发重放失败 → 前端立即清空令牌并跳登录页 |
| `40103` | 401 | `errs.ErrBadCredentials` | 租户不存在/不可用（登录时防枚举）、账号不存在或密码错误 |
| `40300` | 403 | `errs.ErrForbidden` | 已登录但缺少接口所需的 `x-permission` 权限码 |
| `40301` | 403 | `errs.ErrTenantDisabled` | 当前租户已停用或已过 `expire_at` 有效期 |
| `40302` | 403 | `errs.ErrUserDisabled` | 当前用户账号 `status != 1`（已停用） |
| `40400` | 404 | `errs.ErrNotFound` | 资源不存在、记录超出当前 `DataScope`、未知路由或 `x-feature` 功能开关已关闭 |
| `40900` | 409 | `errs.ErrConflict` | 唯一键冲突（如用户名、角色编码、租户编码已存在） |
| `42900` | 429 | `errs.ErrTooManyRequests` | 连续登录失败达到 `security.loginMaxFailures` 触发临时锁定 |
| `50000` | 500 | `errs.ErrInternal` | 未预期内部错误（内部 `cause` 仅记录服务端日志，不暴露给客户端） |

---

## 3. 认证、会话与双令牌轮换机制

```mermaid
sequenceDiagram
    participant W as Web Client (client.ts)
    participant A as Auth Middleware / Handler
    participant S as Session Service (DB + Cache)

    W->>A: POST /api/v1/auth/login {tenantCode, username, password}
    A->>S: 创建 sys_user_session (存 SHA256(refreshToken))
    S-->>W: {accessToken (JWT), refreshToken, expiresIn}

    W->>A: 业务请求 (Authorization: Bearer accessToken)
    alt AccessToken 有效且 sess:revoked:<sid> 未命中
        A-->>W: 200 OK (异步节流更新 last_active_at)
    else AccessToken 已过期
        A-->>W: 401 (code = 40101)
        W->>A: POST /api/v1/auth/refresh {refreshToken} (并发请求共享同一 Promise)
        A->>S: 原子条件更新 WHERE id=? AND refresh_token_hash=? + 校验租户与用户状态
        alt 轮换成功
            S-->>W: 新 {accessToken, refreshToken}
            W->>A: 携带新 accessToken 自动重放原请求
        else 已吊销 / 过期 / 被并发抢先轮换
            S-->>W: 401 (code = 40102)
            W->>W: 清空本地 Token 并跳转 /sign-in
        end
    end
```

- **密码与失败锁定**：密码使用 bcrypt 哈希存储。登录失败按租户隔离计数 `login:fail:<tid>:<username>`，达到 `LoginMaxFailures` 后在 `LoginLockTime` 窗口内直接拒绝并返回 `42900`。所有登录尝试均写入 `sys_login_log`。
- **即时会话吊销**：数据库只存 Refresh Token 的 SHA-256 十六进制摘要。当触发登出、在线监控强踢（`kickSession`）、用户被停用/删除、管理员重置密码（吊销该用户全部会话 `exceptSID=0`）或本人修改密码（保留当前会话 `exceptSID=currentSID`，吊销其余会话）时：
  1. 更新 `sys_user_session.revoked_at = now()`；
  2. 写入缓存键 `sess:revoked:<sid>`（TTL = `jwt.TTL + 1 分钟`），确保尚未过期的 JWT Access Token 在下一次请求经过 `Auth` 中间件时立即被拦截返回 `40102`。
- **活跃度节流**：`Auth` 中间件通过 `sess:active:<sid>`（TTL 1 分钟）节流更新 `sys_user_session.last_active_at`，避免高频请求写库放大。

---

## 4. 多租户隔离与套餐体系

1. **开关与零分支降级**：
   - 配置项 `tenant.enabled` 控制多租户开关；默认租户 ID 固定为 `1`（平台租户 `code = "platform"`）。
   - 当 `tenant.enabled = false` 时：所有登录强制落入租户 `1`；所有标记 `x-feature: tenant` 的路由在 `Feature` 中间件直接返回 `40400`；所有 `feature = 'tenant'` 的菜单在 `VisiblePermissions` 中自动过滤；若收到关闭前签发的非默认租户旧令牌，`CheckActive` 返回 `40102`。业务层无需编写 `if tenantEnabled` 分支。
2. **登录前租户识别与防枚举**：
   - `GET /api/v1/public/tenant/resolve?host=...&code=...` 按 `tenant.resolvers` 配置顺序（`subdomain` 提取 `baseDomain` 下非 `www` 一级子域名 → `code`）匹配可用租户。
   - 为防止租户枚举，租户不存在、已停用或已过期均返回相同结果 `{ matched: false, source: "none" }`；登录接口在租户无效时同样统一返回 `40103`（与密码错误一致）。
   - 系统保留租户编码（`platform`、`www`、`api`、`admin`、`app`、`static`）禁止注册或创建。
3. **GORM 自动租户隔离插件（`tenant_plugin.go`）**：
   - 对所有包含 `TenantID` 字段（嵌入 `model.TenantScoped`）的模型，在 `Query`、`Row`、`Update`、`Delete` 前自动追加 `WHERE tenant_id = <ctx租户>`，在 `Create` 前自动通过反射写入 `TenantID`。
   - **安全默认拒绝**：若 `ctx` 中缺失租户且未显式调用 `ctxkit.SkipTenant(ctx)`，任何对租户表的操作直接返回 `db.ErrTenantMissing`。
   - **使用前提**：必须通过 `db.From(ctx).Model(&model.X{})` 或模型结构体触发 Schema 解析，禁止对租户表直接调用 `db.Table("...")`。
4. **租户创建自举**：平台创建新租户时，在单个事务内自动写入 `sys_tenant`、创建根部门、创建该租户内置 `tenant_admin` 角色（`builtin = true, data_scope = 'all'`）以及初始管理员账号。

---

## 5. 功能权限（RBAC）与 5 级数据权限（DataScope）

### 5.1 功能权限计算公式

1. **租户可见权限全集 `VisiblePermissions(tid)`**：
   - 取 `sys_permission` 中 `status = 1` 的全部记录，依次过滤：
     1. `FeatureEnabled(p.Feature)` 为真；
     2. 若非平台租户，排除 `p.PlatformOnly == true`（如菜单管理、字典管理、租户管理）；
     3. 若多租户开启且非平台租户，必须属于该租户当前**启用状态套餐**（`sys_tenant_package.status = 1`）在 `sys_tenant_package_permission` 中授权的 `permission_id` 集合（套餐停用或不存在时可见权限为空）。
2. **用户有效权限快照 `Snapshot`**：
   - **平台超级管理员**（平台租户 `1` + 启用角色含 `super_admin`）：`SuperAdmin = true`，拥有所有权限；`GET /auth/me` 返回 `permissions: ["*"]`。
   - **租户内置管理员**（启用角色含 `super_admin` 或 `tenant_admin`）：自动拥有当前租户 `VisiblePermissions(tid)` 中的全部权限，无需在 `sys_role_permission` 逐条绑定。
   - **普通用户**：所有启用角色（`sys_role.status = 1`）关联的 `sys_role_permission` 并集 **∩** `VisiblePermissions(tid)`。
3. **菜单树与前端 403 守卫闭环**：
   - `sys_permission` 严格执行三级拓扑：`dir` / `menu` / `link` 只能挂在 `0` 或 `dir` 下；`button` 只能挂在 `menu` 下。
   - `GET /auth/menus` 从用户有效 `PermIDs` 中剔除 `button`，并沿 `parent_id` 自动向上补齐祖先 `dir` 节点后构建树。
   - 前端 `_authenticated/route.tsx` 将 `/auth/menus` 中所有 `type === 'menu'` 的 `path` 建立索引：除 `/` 与 `/profile` 外，访问任何未出现在用户菜单树（或其子路径 `menuPath + '/'`）中的前端路由均会被拦截跳转 `/403`。

### 5.2 5 级数据权限（`perm.DataScope`）

| `data_scope` 值 | 过滤语义 | 计算依赖 |
| :--- | :--- | :--- |
| `all` | 全部可见，不追加 SQL 条件 | `Snapshot.DataAll = true` |
| `dept_and_child` | 用户所属部门及所有下级部门 | 基于 `sys_dept.ancestors` 物化路径（`id = D OR ancestors = P OR ancestors LIKE 'P,%'`） |
| `dept` | 仅用户当前所属部门 | `user.dept_id` |
| `self` | 仅本人创建/归属的数据 | `ownerColumn = user.id`（`Snapshot.DataSelf = true`） |
| `custom` | 角色显式勾选的部门集合 | `sys_role_dept` 关联的 `dept_id` 列表 |

- **多角色并集规则**：`SuperAdmin` 或任一启用角色为 `all` 时，`DataAll = true`；否则将所有部门型角色解析出的部门 ID 去重合并为 `DataDeptIDs`，若任一角色为 `self` 则置 `DataSelf = true`。执行查询时按 `(deptColumn IN DataDeptIDs OR ownerColumn = UserID)` 拼接；若既无可见部门又无 `self`（或 `ownerColumn` 为空），生成 `WHERE 1 = 0` 默认拒绝。
- **单条防越权**：业务 `Service` 在分页 `List` 与单条 `load(ctx, id)` 中均须挂载 `perm.DataScope`，确保直接猜测 ID 调用 `GET/PUT/DELETE` 越权访问时统一返回 `40400`。

### 5.3 缓存键与版本化失效矩阵

| 缓存键格式 | 默认 TTL | 失效方法与触发时机 |
| :--- | :--- | :--- |
| `permver:<tid>` | 永不过期（自增版本号） | `Perm.BumpCurrent(ctx)`：当前租户角色/权限/数据范围、用户角色/状态、**部门层级（影响 `ancestors`）**变更<br/>`Perm.BumpTenant(ctx, tid)`：修改单租户绑定套餐<br/>`Perm.BumpPackage(ctx, pkgID)`：修改套餐权限或状态（遍历关联租户逐一 Bump）<br/>`Perm.BumpAll(ctx)`：增删改全局 `sys_permission`（遍历全部租户逐一 Bump） |
| `perm:<tid>:<ver>:<uid>` | 30 分钟 | 随 `permver:<tid>` 自增自动失效，无需扫描删除单用户键 |
| `tenant:<tid>` | 60 秒 | `Tenants.Invalidate(ctx, tid)`：修改或删除 `sys_tenant` 后立即清除 |

---

## 6. 请求中间件链与操作审计

受保护接口在 `internal/router/router.go` 中的中间件执行顺序严格固定：

```text
RequestID -> Recovery -> Logger -> CORS
  -> [Feature] -> Auth -> [Audit (非 GET 且 !NoAudit)] -> TenantGuard -> Permission -> Handler
```

- **审计覆盖鉴权失败**：`Audit` 刻意置于 `Auth` 之后、`TenantGuard` 与 `Permission` 之前。只要身份合法，即使请求因租户停用（`40301`）或权限不足（`40300`）被拦截，也会连同 `biz_code` 与 `error_message` 一并记录到 `sys_operation_log`。
- **敏感字段脱敏与异步落库**：请求体最多截取 2000 字符，对 JSON 中键名匹配 `password`、`oldpassword`、`newpassword`、`adminpassword`、`refreshtoken`、`token`、`secret`（不区分大小写）的值递归替换为 `"******"`，并在独立 goroutine 中携带 `ctxkit.WithTenant(context.Background(), id.TenantID)` 异步入库。
- **不审计白名单**：`GET` 请求默认不审计；`POST /auth/login`（已有独立 `sys_login_log`）、`POST /auth/refresh`、`POST /auth/logout` 在契约声明 `x-audit: false` 并在路由表声明 `NoAudit: true`。

---

## 7. 自动化一致性护栏清单

1. **契约-路由 6 维硬校验（`TestRoutesMatchContract`）**：位于 `backends/go/internal/router/contract_test.go`，调用 `Routes(nil)` 与 `contracts/openapi.yaml` 逐条比对 `Method + Path`、`OperationID`、`Public`（对应 `security: []`）、`Perm`（对应 `x-permission`）、`Feature`（对应 `x-feature`）及写接口 `NoAudit`（对应 `x-audit: false`），双向零遗漏。
2. **双库迁移成对校验（`TestMigrationsParity`）**：位于 `backends/go/internal/infra/db/migrate_test.go`，强制 `db/migrations/postgres/` 与 `db/migrations/mysql/` 下的 `.sql` 文件列表完全一致。
3. **跨平台静态预检与温和 Hooks（`preflight.mjs` & `.agents/hooks.json`）**：检查迁移 `.up.sql`/`.down.sql` 成对性、下一个迁移号、`sys_permission` 已占用 ID 号段（`1000..3999` 基座保留，`4000+` 业务使用）、`openapi.yaml` 与 `web/src/api/schema.d.ts` 同步状态、`docs/changes/` 活跃任务进度，以及 Go 代码中误用 `.Table(` 绕过租户插件的风险。
4. **内嵌 PG 端到端集成测试（`backends/go/test/integration/`）**：自动拉起真实 PostgreSQL 执行全量 SQL 迁移与种子，端到端验证登录/刷新轮换/吊销、有效权限（角色并集 ∩ 套餐交集）、多租户硬隔离、5 级 `DataScope` 与审计日志脱敏。
