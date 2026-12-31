# RBAC 管理系统基座

一套**前后端分离、契约优先、后端可替换（Go / Java / Python …）、支持多租户开关与 PostgreSQL / MySQL 切换**的企业级 RBAC 管理系统基座，内置多因素认证、OAuth/OIDC、站内信 SSE、通知渠道、租户化字典/BYOS 文件存储、可观测性与全栈代码生成 Studio，方便结合 AI 快速派生业务系统。

## 核心特性

### 架构与工程基座
- **契约优先**：以 [contracts/openapi.yaml](contracts/openapi.yaml)（OpenAPI 3.1.0，当前 **161 个接口 / 118 个路径 / 18 个模块 Tag**）作为唯一事实来源；前端 `src/api/schema.d.ts` 自动生成，后端路由、权限码与响应协议由自动化测试强制校验一致。
- **后端可替换**：前端零后端框架耦合，统一响应信封 `{ code, message, data, requestId, errors? }` 与 5 位业务错误码（`HHHNN`，含 `40104` 验证码、`40105` MFA 校验、`40303` 强制改密、`40304` 强制绑定 MFA）；切换后端只需修改代理目标或 `VITE_API_BASE_URL`。
- **双数据库等价**：PostgreSQL 15+ 为主、MySQL 8.0+ 可切换；**33 张基座表**（7 全局 + 26 租户）通过 `000001`–`000026` 成对纯 SQL 迁移（每库 52 个 up/down 文件、101 条权限种子）维护，并由测试校验结构与回滚一致。
- **国际化与现代前端**：基于 React 19 + Vite + TanStack Router + TanStack Query + Zustand + shadcn/ui + Tailwind CSS v4，支持 **`zh-CN` / `en-US` 双语协商**、用户级语言/时区偏好、动态菜单、路由守卫、`<Can perm="...">` 按钮权限、多标签页、树形表格、级联权限树、RTL 逻辑布局与命令面板（`Ctrl/⌘ + K`）。

### 企业功能矩阵

| 模块域 | 核心能力与可选开关（`features.*`） |
| :--- | :--- |
| **RBAC 与组织岗位** | 用户 CRUD（批量启停/删除、CSV 导入支持 `deptId` / 导出、解锁、敏感字段脱敏 `viewSensitive`）、角色管理（功能权限、5 级 `DataScope`、成员分配、`requireMfa`、CSV 导出）、全局菜单/按钮树、物化路径部门树、多岗位关联 |
| **多租户与套餐** | `tenant.enabled` 一键开关，单/多租户同路径执行；登录前子域名/租户编码识别，登录后仅信 JWT；租户套餐（收缩自动回收权限与失效缓存）、`max_users` 账号配额（套餐默认 + 租户覆盖 + 事务锁）、带审计与 `impersonated` 会话标记的租户模拟、每租户品牌与动态参数覆盖 |
| **安全认证与自助服务** | 双令牌轮换与会话吊销、跨标签页隔离锁屏；**MFA / TOTP**（`mfa`，RFC 6238、恢复码、角色 `requireMfa` + `40304` 强制绑定守卫、管理员重置）；**OAuth2 / OIDC 三方登录与绑定**（`social`，PKCE + 一次性哈希 `state`）；自助注册与找回密码、图形验证码 / Turnstile、密码复杂度/历史/过期策略（`40303` 守卫） |
| **参数、字典与文件存储** | 运行时动态参数（`sys_config` 全局定义 + `sys_tenant_config` 租户覆盖 + 版本化缓存）；租户化字典（系统内置保护、整字典原子克隆覆盖、平台兜底）；文件中心与租户化 **BYOS 存储**（`local` / `s3` + `keyPrefix`、AES-256-GCM 密文配置、双源历史读取、短时哈希票据 / 预签名下载） |
| **公告、站内信与通知** | 通知公告（`notice`，Markdown 正文、受 `DataScope` 校验的附件、已读回执与顶栏铃铛）；站内信与全局持久 **SSE 实时推送**（`message`，`/api/v1/message/stream`）；多渠道邮件 / 短信通知与多语言模板（`notify`，租户覆盖 + 平台兜底、发送日志） |
| **任务调度与可观测性** | 平台专属定时任务（`job`，处理器白名单、Cron 调度、分布式锁、执行日志）；在线会话与强踢、登录 / 操作 / API 访问日志、工作台实时统计、服务与缓存监控（`server-monitor`）；**Prometheus `/metrics`**（生产环境需携带 `Authorization: Bearer <token>` 或 `X-Metrics-Token`）与 **W3C Trace Context**（`traceparent`） |
| **开发工具与代码生成** | 仅 `app.env=dev` 可开启（`devtools`）：在线 API 文档页（`/devtools/api-docs`，后端契约接口 `/api/v1/devtools/openapi`）与纯 Node 22+ 全栈 **Codegen Studio**（单表 / 树表一键生成 OpenAPI、双库迁移、Go 模块、React Pro CRUD 页面、双语字典并支持带哈希校验的一键撤销） |

### 安全亮点
- **多租户硬隔离**：GORM 租户插件对未显式放行的裸 `.Table()` 查询默认 Fail-Closed；租户级敏感字段与存储/通知密钥使用 AES-256-GCM 加密落库（建议生产独立配置 `security.encryptionKey`）。
- **权限防越权**：角色编辑/授权强制执行权限子集、数据范围子集、`GuardTargetUsers` 与防自提权检查；无 `system:user:viewSensitive` 时后端脱敏且忽略回传脱敏值。
- **出站与传输防护**：`netguard` 默认阻断内网/回环/NAT64/Teredo/6to4 出站 SSRF；流式文件上传校验内容类型与大小上限；敏感凭证、MFA/验证码与请求体字段在异步审计日志中自动脱敏；支持 IP 黑白名单、限流与登录失败锁定。

## 仓库结构

```text
.
├─ AGENTS.md                  # AI 协作总宪法（架构铁律 + S/M/L 迭代分级 + Skills 路由）
├─ CLAUDE.md                  # Claude Code 等工具的桥接入口（引用 AGENTS.md）
├─ .agents/
│  ├─ skills/                 # 6 个项目专属 Skills（rbac-iterate / new-module / contract-migration / frontend-page / verify / derive-project）
│  ├─ hooks.json              # Antigravity 温和漂移提醒 Hooks
│  └─ scripts/                # Hook 脚本
├─ contracts/
│  └─ openapi.yaml            # 唯一接口契约（OpenAPI 3.1.0，161 操作 / 18 Tags）
├─ db/
│  ├─ AGENTS.md               # 数据库迁移与权限种子规范
│  └─ migrations/
│     ├─ postgres/            # PostgreSQL 15+ 迁移与种子（000001..000026，共 52 文件）
│     └─ mysql/               # MySQL 8.0+ 成对迁移与种子（000001..000026，共 52 文件）
├─ backends/
│  └─ go/                     # Go 参考实现（Gin + GORM，含嵌入式 PG 端到端集成测试）
├─ web/                       # React 19 + shadcn/ui 前端 SPA（含 Vitest 浏览器测试）
├─ tools/
│  └─ codegen/                # 纯 Node 22+ 全栈代码生成引擎、模板、Vite 开发中间件与测试
├─ deploy/                    # Dockerfile、Nginx（含 SSE / 25m 上传配置）、Docker Compose（PG / MySQL）
├─ render.yaml / railway.toml # 免费云演示站后端部署配置（Render Blueprint / Railway Config-as-Code）
├─ .github/workflows/         # CI（双库 Go -race + Preflight + Codegen + Web 全检）与 Deploy Demo（Cloudflare Pages + Railway/Render）
└─ docs/
   ├─ decisions.md            # 架构决策记录（ADR）
   ├─ deploy-demo.md          # 零成本在线演示站部署指南（Cloudflare Pages + Railway/Render + Neon）
   ├─ specs/                  # 12 份现行活规格库（core-rbac / i18n / sys-config / dict / file-storage / notice / job / codegen / message / notify / social / mfa）
   └─ changes/                # M/L 级迭代计划与历史归档（archive/）
└─ docs-site/                 # 类若依零基础官方中文教程文档站（VitePress + 可缩放 Mermaid 架构/ER/时序图）
```

> **新手教程文档站**：想从零基础图文并茂地学习本基座的架构设计、33 张表 ER 关系、18 大功能模块与二开实战？直接访问在线教程 **[https://backbay2-yzg.github.io/go-shadcn-rbac/](https://backbay2-yzg.github.io/go-shadcn-rbac/)**，或本地运行 `cd docs-site && pnpm install && pnpm dev`（或 `make dev-docs`）打开 `http://localhost:5174`！

## 快速启动

### 方式一：Docker Compose（推荐）

生产 Compose 模板强制要求设置至少 32 字符的 `JWT_SECRET`，并挂载持久化卷 `rbac_uploads:/app/uploads`；Nginx 默认开启 `client_max_body_size 25m` 及 `/api/v1/message/stream` 专用无缓冲 SSE 代理。

```bash
# 使用 PostgreSQL（默认）
JWT_SECRET="replace-with-a-strong-secret-at-least-32-chars" \
  docker compose -f deploy/docker-compose.yml up -d --build

# 或切换为 MySQL 8.0
JWT_SECRET="replace-with-a-strong-secret-at-least-32-chars" \
  docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.mysql.yml up -d --build
```

访问 `http://localhost:3000`，默认平台管理员账号：**`admin` / `admin123`**（租户编码留空即平台租户 `1`）。

开启多租户启动：

```bash
JWT_SECRET="replace-with-a-strong-secret-at-least-32-chars" \
TENANT_ENABLED=true TENANT_BASE_DOMAIN=app.example.com \
  docker compose -f deploy/docker-compose.yml up -d --build
```

### 方式二：本地开发

1. **准备数据库**（二选一）：
   - **零安装内嵌 PostgreSQL**（推荐本地体验，数据持久化在 `~/.rbac-dev-pg`，与默认 `config.yaml` 开箱匹配）：
     ```bash
     cd backends/go
     go run ./cmd/devpg
     ```
   - **自有 PostgreSQL / MySQL**：复制 `backends/go/config.yaml` 为 `backends/go/config.local.yaml`，修改 `database.driver`（`postgres` 或 `mysql`）和 `database.dsn`（提前创建空库 `rbac`）。
2. **启动 Go 后端**（`autoMigrate: true` 会在启动时自动建表并写入初始数据）：

```bash
cd backends/go
# 选项一（devpg）：直接加载默认 config.yaml
go run ./cmd/server serve

# 选项二（自有 PostgreSQL / MySQL）：指定本地覆盖配置 config.local.yaml
go run ./cmd/server -c config.local.yaml serve
```

也可手动管理迁移（使用默认 `config.yaml` 时可省略 `-c config.local.yaml`）：

```bash
go run ./cmd/server [-c config.local.yaml] migrate up
go run ./cmd/server [-c config.local.yaml] migrate version
go run ./cmd/server [-c config.local.yaml] migrate down 1
```

3. **启动前端**：

```bash
cd web
pnpm install
pnpm dev
```

访问 `http://localhost:5173`（Vite 自动将 `/api` 代理到 `http://127.0.0.1:8080`；开发态按需开启 `features.devtools: true` 后可使用 API 文档与 Codegen Studio）。

### 方式三：零成本在线演示站（Cloudflare Pages + Railway / Render + Neon）

仓库内置演示保护模式（`APP_DEMO_MODE=true`，错误码 `40305`）、登录页冷启动预热提示、演示账号一键填入以及 [render.yaml](render.yaml)、[railway.toml](railway.toml)、[deploy-demo.yml](.github/workflows/deploy-demo.yml) 自动部署模板，详细步骤见 [docs/deploy-demo.md](docs/deploy-demo.md)。

## 验证与测试

```bash
# 1. 仓库静态预检（跨平台 Node 22+：迁移成对、权限 ID 段、契约同步、变更归档、.Table 扫描）
node .agents/skills/rbac-verify/scripts/preflight.mjs --strict

# 2. Go 后端静态检查、竞态检测与单元测试（含路由/契约一致性与 PG/MySQL 迁移成对校验）
cd backends/go
go vet ./...
go test -race -count=1 ./internal/...
go test -count=1 ./...

# 3. Go 端到端集成测试（内嵌 PostgreSQL，覆盖单/多租户、安全隔离、MFA、OAuth、配额与可观测性）
RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/

# 或使用指定 MySQL 空库运行同一套端到端集成测试
RBAC_TEST_DRIVER=mysql \
RBAC_TEST_DSN="root:pwd@tcp(127.0.0.1:3306)/rbac_test?charset=utf8mb4&parseTime=true&loc=UTC" \
go test -v -count=1 ./test/integration/

# 4. 代码生成引擎与 Vite 开发中间件测试（在仓库根目录运行；加 RBAC_CODEGEN_GO_TEST=1 追加 Go 编译与契约校验）
RBAC_CODEGEN_GO_TEST=1 node --test tools/codegen/engine.test.mjs tools/codegen/dev-middleware.test.mjs

# 5. 前端契约类型生成、构建、Lint、格式校验与无头浏览器测试
cd web
pnpm gen:api        # 从 contracts/openapi.yaml 重新生成 src/api/schema.d.ts
pnpm build          # 生成路由树 + TypeScript 校验 + Vite 打包
pnpm lint           # ESLint 校验
pnpm format:check   # Prettier LF 格式校验
pnpm test           # Vitest 浏览器测试（首次需 pnpm test:browser:install）
```

## 接入其他语言后端（Java / Python …）

1. 在 `backends/<lang>/` 下新建实现，读取 `db/migrations/{postgres,mysql}/` 初始化同一套表结构。
2. 按 `contracts/openapi.yaml` 与 `docs/specs/*.md` 实现所有路径、统一响应体、错误码（`x-error-codes`）、`x-feature` 开关和 `x-permission` 鉴权。
3. 将前端 `VITE_PROXY_TARGET`（开发）或 `deploy/nginx.conf`（生产）指向新后端即可无缝切换。

## 用 AI 派生新项目 / 新增模块

AI 在修改本仓库时会自动遵循根目录的 [AGENTS.md](AGENTS.md)（修改 `db/`、`backends/go/`、`web/` 前还需读取对应子目录的 `AGENTS.md`），并按需加载 `.agents/skills/` 中的专属 Skills：需求按 S / M / L 分级（`rbac-iterate`），M/L 级在 `docs/changes/` 留痕，收尾统一走 `rbac-verify` 验收。派生新项目或接入其他语言后端见 `rbac-derive-project`。新增完整业务模块可直接通过 `tools/codegen`（或 `rbac-new-module`）按以下顺序落地：

1. 更新 `contracts/openapi.yaml`（路径、模型、`x-permission`、`x-feature`）。
2. 在 `db/migrations/postgres/` 与 `db/migrations/mysql/` 成对新增迁移脚本（建表 + 写入 `10000+` 段菜单与按钮权限）。
3. 后端在 `internal/model/`、`internal/module/<x>/`、`internal/router/` 中实现并注册路由，补充集成测试。
4. 前端执行 `pnpm gen:api`，更新 `web/src/api/{types,index}.ts`（必要时在 `web/src/lib/icons.ts` 注册新图标）与双语文件，在 `web/src/features/<x>/` 与 `web/src/routes/_authenticated/<x>/` 新增页面。
5. 运行完整验证套件（`preflight.mjs --strict`、Go `vet`/`-race`/内嵌 PG 集成测试、Codegen 测试与前端 `build`/`lint`/`format:check`/`test`）并归档迭代文档。
