# 零成本在线演示站部署指南（Cloudflare Pages + Railway / Render + Neon）

本文档提供本 RBAC 管理系统基座的**零成本、免绑卡公开演示站**完整部署方案：

- **前端静态托管**：Cloudflare Pages（静态流量无限、原生 SPA 路由支持、`web/public/_redirects` 与 `_headers` 已内置）
- **Go 后端容器**（二选一）：
  - **Railway Free**（推荐：免绑卡、每月 \$5 免费额度、冷启动数秒、根目录已内置 [railway.toml](../railway.toml)）
  - **Render Free**（备选：免绑卡、每月 750 小时 Web 服务永久不过期、冷启动约 30–60 秒、根目录已内置 [render.yaml](../render.yaml)）
- **PostgreSQL 数据库**：Neon Free（免绑卡、1 GB 存储永久不过期、闲置 5 分钟自动缩容、来请求毫秒级唤醒）
- **自动部署**：GitHub Actions [deploy-demo.yml](../.github/workflows/deploy-demo.yml)（`CI` 通过后自动触发，默认关闭直至配置完 Secret 与 `DEMO_DEPLOY_ENABLED=true`，不会影响日常 CI）

> **为什么无需 Redis？** Go 后端在 `APP_REDIS_ADDR` 留空时自动降级为进程内缓存；开启 `APP_DEMO_MODE=true` 后还会自动跳过后台 30 秒定时任务 DB 轮询，保证免费云实例与 Neon 闲置时彻底休眠、零额度浪费。

---

## 架构与数据流

```text
访客浏览器
   │  (HTTPS, 静态 SPA 毫秒首屏)
   ▼
Cloudflare Pages (web/dist + _redirects + _headers)
   │  1) 打开 /sign-in 自动请求 GET /api/v1/public/config 预热（超 1.2s 展示唤醒进度）
   │  2) 展示演示账号卡片（admin / admin123）支持一键填入
   ▼  (CORS + Bearer JWT)
Railway / Render (deploy/Dockerfile.go, APP_DEMO_MODE=true)
   │  - 自动识别云平台 PORT 与 DATABASE_URL / APP_DATABASE_DSN
   │  - 首次启动 autoMigrate 自动建表并写入初始权限与 admin/admin123
   │  - DemoGuard 放行只读浏览/登录/锁屏校验/租户模拟，拦截其余写操作返回 40305
   ▼  (TLS / sslmode=require)
Neon PostgreSQL (Direct Connection)
```

---

## 第 1 步：创建 Neon 免费 PostgreSQL 数据库

1. 访问 [Neon Console](https://console.neon.tech/) 使用 GitHub 登录并创建新项目（区域建议选 **AWS Singapore `ap-southeast-1`**，与新加坡后端同区低延迟）。
2. 在项目 Dashboard 点击 **Connect**，复制连接串：
   - **关键注意**：请取消勾选 *Connection pooling*，使用 **Direct connection**（主机名**不含** `-pooler`），格式类似：
     ```text
     postgresql://<user>:<password>@ep-xxxx.ap-southeast-1.aws.neon.tech/neondb?sslmode=require
     ```
   - 原因：`golang-migrate` 启动自动迁移时会使用 PostgreSQL 会话级 `pg_advisory_lock`，PgBouncer 事务连接池不支持会话级锁。
3. 无需手工导入 SQL——后端启动时 `APP_DATABASE_AUTO_MIGRATE=true` 会自动执行全部 26 组迁移并初始化默认管理员 **`admin` / `admin123`**。

---

## 第 2 步：部署 Go 后端（Railway 与 Render 二选一）

后端已原生兼容以下云平台环境变量，无需改代码：
- 自动读取云平台注入的 `PORT`（当 `APP_SERVER_ADDR` 未显式设置时自动监听 `:$PORT`）；
- 自动读取 `DATABASE_URL`（当 `APP_DATABASE_DSN` 未显式设置时作为数据库 DSN）；
- 启动数据库连接超时已放宽至 `15s` 以兼容 Neon 冷启动唤醒。

### 环境变量清单（Railway / Render 通用）

| 变量名 | 建议值 | 说明 |
| :--- | :--- | :--- |
| `APP_ENV` | `prod` | 生产模式（自动关闭 `devtools`、开启 Release 模式） |
| `APP_DEMO_MODE` | `true` | **必须开启**：启用演示保护模式（拦截写操作返回 `40305` + 关闭后台任务轮询） |
| `APP_DATABASE_DRIVER` | `postgres` | 数据库驱动 |
| `APP_DATABASE_DSN` | `postgresql://...` | 第 1 步复制的 Neon Direct 连接串（也可直接设为 `DATABASE_URL`） |
| `APP_DATABASE_AUTO_MIGRATE` | `true` | 启动自动建表与初始化种子 |
| `APP_JWT_SECRET` | `>=32 位随机串` | 严禁使用默认占位符；可用 `openssl rand -base64 36` 生成 |
| `APP_SECURITY_ENCRYPTION_KEY` | `>=32 位随机串` | 敏感配置 AES-256-GCM 独立加密密钥 |
| `APP_OBSERVABILITY_METRICS_ENABLED` | `false` | 演示站关闭 `/metrics` |
| `APP_TENANT_ENABLED` | `true` | 开启多租户（可演示租户列表、套餐与租户模拟视角） |
| `APP_FEATURES` | `notice=true,message=true,job=true,server-monitor=true` | 展示公告、站内信 SSE、定时任务（只读）、服务/缓存监控 |
| `APP_SERVER_CORS_ORIGINS` | `https://<你的项目>.pages.dev` | 第 3 步获得 Cloudflare Pages 域名后填入（多个用逗号分隔） |
| `APP_SERVER_TRUSTED_PROXIES` | `10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,127.0.0.1` | 信任云平台反向代理传递真实客户端 IP |

### 选项 2A：部署到 Railway Free（推荐，冷启动最快）

1. 访问 [Railway](https://railway.com/) 用 GitHub 登录 → **New Project → Deploy from GitHub repo**，选择本仓库。
2. Railway 会自动识别仓库根目录的 [railway.toml](../railway.toml)（使用 `deploy/Dockerfile.go` 构建，健康检查 `/api/v1/health`）。
3. 进入该服务的 **Variables** 页面，按上表填入环境变量。
4. 进入 **Settings → Networking → Generate Domain**，获得公开域名（如 `https://go-shadcn-rbac-demo.up.railway.app`），后端 API 基地址即为：
   ```text
   https://go-shadcn-rbac-demo.up.railway.app/api/v1
   ```
5. （可选，接入 GitHub Actions 触发部署）在 Railway 项目 **Settings → Tokens** 生成项目级 `RAILWAY_TOKEN`；如果希望仅在 CI 通过后再部署，可在 Railway 服务设置中关闭 Git Auto-Deploy。

### 选项 2B：部署到 Render Free（750 小时/月固定额度）

1. 访问 [Render Dashboard](https://dashboard.render.com/) 用 GitHub 登录 → **New → Blueprint**，选择本仓库。
2. Render 会自动读取根目录 [render.yaml](../render.yaml)，预填除敏感变量外的全部配置（`APP_JWT_SECRET` 和 `APP_SECURITY_ENCRYPTION_KEY` 由 Render 自动生成随机强密钥）。
3. 在弹出的输入框中填入 `APP_DATABASE_DSN`（Neon Direct 连接串）与 `APP_SERVER_CORS_ORIGINS`（先填 `*`，第 3 步拿到 Pages 域名后再收紧为实际域名）。
4. 部署完成后获得公开域名（如 `https://go-shadcn-rbac-demo-api.onrender.com`），API 基地址为：
   ```text
   https://go-shadcn-rbac-demo-api.onrender.com/api/v1
   ```
5. （可选，接入 GitHub Actions 触发部署）进入 Render 服务 **Settings → Deploy Hook** 复制 Hook URL，并在需要由 CI 门控时将 **Auto-Deploy** 设为 `No`。

> **验证后端**：浏览器或终端访问 `GET https://<后端域名>/api/v1/public/config`，确认返回 `"code": 0` 且 `"demoMode": true`。

---

## 第 3 步：创建 Cloudflare Pages 项目

1. 登录 [Cloudflare Dashboard](https://dash.cloudflare.com/) → **Workers & Pages → Create → Pages**，创建一个空项目（Direct Upload）或先命名为如 `go-shadcn-rbac`（建议全部小写字母/数字/连字符），获得域名 `https://go-shadcn-rbac.pages.dev`。
2. 获取 **Account ID**（在 Workers & Pages 右侧栏可复制）。
3. 前往 **My Profile → API Tokens → Create Token**，创建一个仅含 **Account → Cloudflare Pages → Edit** 权限的 Token。
4. 回到第 2 步的 Railway / Render，把环境变量 `APP_SERVER_CORS_ORIGINS` 更新为你的 Cloudflare Pages 域名（如 `https://go-shadcn-rbac.pages.dev`）。

> 也可以不使用 GitHub Actions，直接在 Cloudflare Pages 后台绑定 GitHub 仓库：Root directory 填 `web`，Build command 填 `pnpm build`，Build output directory 填 `dist`，并配置相同的 `VITE_*` 环境变量。推荐优先走下方 GitHub Actions，这样只有 `CI` 全绿后才会发布新版本。

---

## 第 4 步：配置 GitHub Actions 自动部署

在 GitHub 仓库 **Settings → Secrets and variables → Actions** 中配置以下内容：

### Repository Secrets（敏感凭据）

| Secret 名称 | 必填 | 说明 |
| :--- | :--- | :--- |
| `CLOUDFLARE_API_TOKEN` | 是 | 第 3 步创建的 Cloudflare API Token（含 `Cloudflare Pages: Edit`） |
| `CLOUDFLARE_ACCOUNT_ID` | 是 | Cloudflare Account ID |
| `RAILWAY_TOKEN` | 二选一（可选） | Railway 项目级 Token（使用 Railway 且希望由 CI 触发部署时配置） |
| `RENDER_DEPLOY_HOOK_URL` | 二选一（可选） | Render 服务 Deploy Hook URL（使用 Render 且希望由 CI 触发部署时配置） |

> 若后端直接启用了 Railway / Render 自带的 Git Auto-Deploy，则 `RAILWAY_TOKEN` 与 `RENDER_DEPLOY_HOOK_URL` 可留空，`deploy-demo.yml` 会自动跳过后端触发并继续执行后端健康检查 + 前端 Cloudflare Pages 部署。

### Repository Variables（非敏感配置）

| Variable 名称 | 必填 | 示例值 | 说明 |
| :--- | :--- | :--- | :--- |
| `CLOUDFLARE_PAGES_PROJECT` | 是 | `go-shadcn-rbac` | Cloudflare Pages 项目名 |
| `DEMO_API_BASE_URL` | 是 | `https://xxx.up.railway.app/api/v1` | 后端完整 API 基地址（含 `/api/v1`） |
| `DEMO_DEPLOY_ENABLED` | 推荐 | `true` | 设为 `true` 后，每次 `main` 分支 `CI` 通过时自动部署；未设置时仅支持手动触发 |
| `DEMO_API_TIMEOUT_MS` | 否 | `65000` | 前端请求超时毫秒数（默认 `65000`，覆盖 Render 免费档冷启动） |
| `RAILWAY_SERVICE` | 否 | `go-shadcn-rbac-demo-api` | Railway 项目内有多个服务时指定目标服务名 |
| `DEMO_USERNAME` | 否 | `admin` | 登录页“一键填入”的演示用户名（默认 `admin`） |
| `DEMO_PASSWORD` | 否 | `admin123` | 登录页“一键填入”的演示密码（默认 `admin123`） |
| `DEMO_TENANT_CODE` | 否 | 留空 | 默认租户编码（留空为平台租户） |

### 首次手动触发验证

1. 打开仓库 **Actions → Deploy Demo → Run workflow**。
2. 勾选 `deploy_backend` 与 `deploy_web`，点击 **Run workflow**。
3. 运行完成后在 Job Summary 查看 Cloudflare Pages 生产地址，打开页面验证：
   - 后端休眠冷启动时：登录页 1.2 秒后出现“正在唤醒演示后端服务…”进度提示，唤醒后自动转为绿色就绪状态；
   - 登录卡片下方出现“在线演示账号（只读保护）”卡片，点击 **一键填入** → **登录** 即可进入后台；
   - 进入后台后顶部展示蓝色“在线演示模式（只读保护）”横幅；
   - 任意尝试新增/修改/删除操作均弹出 `40305` 双语提示，不会修改数据库数据。

---

## 演示保护模式机制说明

当后端设置 `APP_DEMO_MODE=true`（或 `config.yaml` 中 `app.demoMode: true`）时：

1. **接口保护（`middleware.DemoGuard`，错误码 `40305`）**：
   - **全部放行**：所有 `GET` 只读查询与导出接口，以及 `login`、`refreshToken`、`logout`、`verifyPassword`（锁屏解锁体验）、`verifyMFALogin`、`impersonateTenant`（多租户视角切换体验）。
   - **全部拦截**：其余所有 `POST` / `PUT` / `DELETE` 写接口（包括改密码、修改/删除用户与角色、开关 MFA、清空日志、触发定时任务、自助注册/发送邮件短信等），在经过正常 `Auth` / `Permission` 鉴权后统一返回 HTTP `403` / `code: 40305`（支持 `zh-CN` 与 `en-US` 自动翻译）。
2. **后台任务休眠友好**：`job.StartScheduler` 自动跳过 30 秒定时 DB 轮询，保证免费云实例与 Neon 无人访问时能彻底休眠，不消耗免费额度。
3. **前端识别与引导**：`GET /api/v1/public/config` 返回 `demoMode: true`；同时前端支持构建期 `VITE_DEMO_MODE=true`，在后端尚未唤醒前即可展示演示模式提示。

---

## 本地快速验证演示模式

```powershell
# 1. 启动内嵌 PostgreSQL（如尚未启动）
cd backends/go
go run ./cmd/devpg

# 2. 新终端：以演示保护模式启动 Go 后端
cd backends/go
$env:APP_DEMO_MODE="true"; $env:APP_TENANT_ENABLED="true"; $env:APP_FEATURES="notice=true,message=true,job=true,server-monitor=true"
go run ./cmd/server serve

# 3. 新终端：启动前端（访问 http://localhost:5173）
cd web
pnpm dev
```
