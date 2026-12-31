# 6.3 新手高频报错与 1 分钟排错 FAQ

> **一句话看懂**：写代码不怕报错，就怕对着英文报错干瞪眼。本篇按 **「启动环境 / 数据库迁移 / 登录与权限 / 前端页面 / 多租户与扩展」** 整理了 20+ 真实高频问题，直接按 `Ctrl + F` 或顶栏搜索框搜关键词即可 1 分钟定位解决！

---

## 一、环境搭建与启动类

### Q1：运行 `go run ./cmd/devpg` 卡住或下载超时怎么办？
- **原因**：`devpg` 首次运行需要下载对应操作系统的内嵌 PostgreSQL 压缩包，直连海外源可能较慢。
- **解法**：设置国内阿里云镜像环境变量后再启动：
  - PowerShell：`$env:RBAC_TEST_PG_REPO="https://maven.aliyun.com/repository/public"; go run ./cmd/devpg`
  - Bash：`RBAC_TEST_PG_REPO=https://maven.aliyun.com/repository/public go run ./cmd/devpg`

### Q2：Docker Compose 启动提示 `Set JWT_SECRET (>=32 chars)`？
- **原因**：生产 Compose 模板禁止空或弱密钥，强制传入至少 32 位字符的 `JWT_SECRET`。
- **解法**：按 [1.3 5 分钟跑起来](/getting-started/03-quick-start) 传入环境变量即可。

### Q3：启动后端提示 `bind: address already in use`（8080 或 5432 端口被占）？
- **原因**：电脑上已经有另一个程序占了 8080 端口（或已装本机 PostgreSQL 占了 5432 端口）。
- **解法**：改 `config.local.yaml` 里的 `server.addr`（同时在 `web/.env.local` 改 `VITE_PROXY_TARGET`），或停掉占用进程。

### Q4：为什么我改了 `config.yaml`，开启 `devtools: true` 还是看不到 API 文档和 Codegen Studio？
- **检查 3 点**：
  1. 确认 `app.env` 必须是 **`dev`**（`prod` 环境下强制关闭 `devtools`）；
  2. 确认登录的是**平台租户 `1`（租户编码留空）**的 `admin`（`devtools` 菜单标记 `platform_only = true`）；
  3. 修改配置后**重启 Go 后端**并刷新浏览器。

---

## 二、数据库与迁移类

### Q5：MySQL 建表迁移报错 `BLOB/TEXT column 'content' can't have a default value`？
- **原因**：MySQL 8.0 不允许给 `TEXT`/`MEDIUMTEXT`/`JSON` 列写 `DEFAULT ''`。
- **解法**：MySQL 迁移脚本中改为 `TEXT NULL` 或 `MEDIUMTEXT NULL`（详见 [2.6 双数据库等价架构](/architecture/06-dual-database)）。

### Q6：`TestMigrationsParity` 或 `preflight.mjs` 报错迁移文件不配对？
- **原因**：只写了 `postgres/` 没写 `mysql/`，或者少了 `.down.sql`。
- **解法**：每次迁移必须严格提供 **4 个同编号、同文件名**的 SQL 文件（`postgres/{up,down}` + `mysql/{up,down}`）。

### Q7：Go 代码查数据库突然报 `db.ErrTenantMissing`？
- **常见 2 个根因**：
  1. 对租户表直接写了 `db.From(ctx).Table("sys_user")` —— GORM 租户插件 Fail-Closed 熔断！改为 **`.Model(&model.User{})`**；
  2. 在公开接口或后台异步 goroutine 里查租户表，忘了先执行 **`ctx = ctxkit.WithTenant(ctx, tid)`**。

### Q8：明明调用了 `Updates(&model.User{Status: 2, Remark: ""})`，为什么空字符串或 `false` 没更新进去？
- **原因**：GORM 传结构体 `Updates` 默认忽略零值（`0`、`""`、`false`）。
- **解法**：更新含零值字段一律改用 **`Updates(map[string]any{"status": 2, "remark": ""})`**。

---

## 三、登录、认证与 403/404 权限类

### Q9：我是 `super_admin`，为什么访问我新写的页面居然跳转到了 `/403`？
- **99% 是这个原因**：`web/src/routes/_authenticated/route.tsx` 会拿当前 URL 去匹配 `/auth/menus` 返回的启用菜单列表。
- **解法**：检查 `sys_permission` 表里是否插入了 `type = 'menu'`、`status = 1` 且 **`path` 与你的前端路由路径完全一致** 的记录！

### Q10：开启多租户后，新建的业务菜单在平台管理员能看到，切到普通租户就看不见了？
- **原因**：新增非平台权限时忘了把权限 ID 同步插入标准租户套餐 `sys_tenant_package_permission (package_id = 1)`！
- **解法**：在迁移 `.up.sql` 中补上授权标准套餐的 SQL（已有自定义套餐需在界面手工勾选）。

### Q11：调某个接口明明 ID 存在，后端却返回 `40400`？
- **排查 3 个可能**：
  1. 该接口声明了 `x-feature`，但对应功能开关未在 `config.yaml` 打开；
  2. 该记录超出了当前用户的 **5 级 `DataScope`** 数据范围（系统有意回 `40400` 防探测存在性）；
  3. 该记录属于另一个 `tenant_id`（多租户自动隔离）。

### Q12：登录成功后无论点哪个菜单，都被强行弹回 `/profile`（接口返回 `40303` 或 `40304`）？
- **原因**：这是正常的企业安全守卫！
  - `40303`：该账号被管理员重置了密码或密码已过期，必须先在个人中心修改密码；
  - `40304`：开启了 `features.mfa` 且当前用户的角色勾选了“强制开启 MFA”，必须先在个人中心扫码绑定动态口令。

### Q13：为什么管理员改了角色权限或调了部门层级，没有立刻生效？
- **原因**：如果你是在写新接口，可能漏掉了权限缓存版本号递增！
- **解法**：在对应 Service 事务完成后调用 `s.app.Perm.BumpCurrent(ctx)`（详见 [5.4 缓存失效调用表](/development/04-backend-dev-guide)）。

---

## 四、前端开发与构建类

### Q14：前端页面打开下拉框直接白屏报错 `A <Select.Item /> must have a value prop that is not an empty string`？
- **原因**：Radix UI 的 `<SelectItem>` 严禁 `value=""`。
- **解法**：筛选栏“全部”用 `'all'`，表单“无”用 `'__none__'`，树形根节点用 `'0'`。

### Q15：前端报错 `import { useDialogState } ... does not provide an export named 'useDialogState'`？
- **原因**：`useDialogState` 是 `src/hooks/` 里唯一使用**默认导出**的 Hook！
- **解法**：改为 `import useDialogState from '@/hooks/use-dialog-state'`。

### Q16：新增路由文件后，TypeScript 报路由类型不存在或页面 404？
- **解法**：在 `web/` 下执行 **`pnpm gen:routes`**（或 `pnpm build`）重新生成 `src/routeTree.gen.ts`。

### Q17：提交表单失败时，屏幕上同时弹出两个重复的红色错误 Toast？
- **原因**：全局 `MutationCache` 默认会弹一次 Toast，你的 `onError` 里又弹了一次。
- **解法**：所有表单提交的 `useMutation` 务必加上 **`meta: { silent: true }`** 并统一用 `onError: (e) => handleServerError(e, form)`。

---

## 五、扩展模块与部署类

### Q18：本地联调 MinIO（`http://127.0.0.1:9000`）或内网 SMTP/OAuth 报错被拒绝连接？
- **原因**：`netguard` 默认开启 SSRF 防护，自动阻断所有指向本机/内网的出站请求。
- **解法**：仅在**本地开发环境**的 `config.local.yaml` 中设置 `security.allowPrivateOutbound: true`（生产环境务必保持 `false`！）。

### Q19：站内信和强踢事件经 Nginx 后没有实时弹出，而是卡很久才一起出来？
- **原因**：Nginx 默认开启响应缓冲，把 SSE 事件流攒在内存里不发。
- **解法**：确保 Nginx 针对 `location = /api/v1/message/stream` 配置了 **`proxy_buffering off; proxy_cache off;`**。

### Q20：打开 `/monitor/api-logs` 页面一直是空的？
- **原因**：全量 API 访问日志默认关闭，防止不必要的高频写库。
- **解法**：到「系统管理 → 参数配置」把 `audit.apiLog.enabled` 改为 `true` 即可立即开始记录！

---

下一篇教你如何本地预览、打包和免费部署你正在看的这套教程文档站：[6.4 本教程文档站的运行与静态部署](/operations/04-deploy-docs-site)。
