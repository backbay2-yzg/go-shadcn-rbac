# RBAC 管理系统基座

一套**前后端分离、契约优先、后端可替换（Go / Java / Python …）、支持多租户开关与 PostgreSQL / MySQL 切换**的 RBAC 管理系统基座，方便后续结合 AI 快速派生新项目。

## 特性

- **契约优先**：以 [contracts/openapi.yaml](contracts/openapi.yaml) 作为唯一接口规范；前端 TypeScript 类型自动生成，后端路由表与权限码由单元测试强制校验一致性。
- **后端可替换**：前端零后端框架耦合，通过统一响应体 `{ code, message, data, requestId, errors? }` 与 5 位业务错误码（`HHHNN`）通信；切换后端只需修改代理目标或 `VITE_API_BASE_URL`。
- **可关闭的多租户**：共享表 + `tenant_id` + 默认平台租户（`1`），关闭与开启走**同一套代码路径**；登录前支持**子域名**与**租户编码**识别链，登录后只信任 JWT 中的租户。
- **完整 RBAC + 数据权限**：
  - 功能权限：目录 / 菜单 / 按钮 / 外链；有效权限 = 用户启用角色并集 ∩ 租户套餐权限。
  - 数据权限：`all`、`dept_and_child`、`dept`、`self`、`custom`，多角色取并集。
  - 租户套餐：套餐收缩时同步收回下属租户角色权限并使权限缓存立即失效。
- **双数据库支持**：PostgreSQL 15+ 为主、MySQL 8.0+ 可切换；纯 SQL 迁移文件双目录维护并由测试校验一一对应。
- **现代前端基座**：基于 `satnaing/shadcn-admin`（React 19 + Vite + TanStack Router + TanStack Query + shadcn/ui + Tailwind CSS v4），内置动态菜单、路由守卫、`<Can perm="...">` 按钮权限、**多标签页**、树形表格、级联权限树与命令搜索（`Ctrl/⌘ + K`）。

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
│  └─ openapi.yaml            # 唯一接口契约（OpenAPI 3.1）
├─ db/migrations/
│  ├─ postgres/               # PostgreSQL 迁移与初始种子数据
│  └─ mysql/                  # MySQL 8.0 迁移与初始种子数据
├─ backends/
│  └─ go/                     # Go 参考实现（gin + GORM）
├─ web/                       # React + shadcn/ui 前端 SPA
├─ deploy/                    # Dockerfile、Nginx、Docker Compose（PG / MySQL）
└─ docs/
   ├─ decisions.md            # 关键架构决策记录
   ├─ specs/                  # 现行活规格库（基线 core-rbac.md）
   └─ changes/                # M/L 级迭代计划与归档（archive/）
```

## 快速启动

### 方式一：Docker Compose（推荐）

```bash
# 使用 PostgreSQL（默认）
docker compose -f deploy/docker-compose.yml up -d --build

# 或切换为 MySQL 8.0
docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.mysql.yml up -d --build
```

访问 `http://localhost:3000`，默认平台管理员账号：**`admin` / `admin123`**。

开启多租户启动：

```bash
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
go run ./cmd/server -c config.local.yaml serve
```

也可手动管理迁移：

```bash
go run ./cmd/server -c config.local.yaml migrate up
go run ./cmd/server -c config.local.yaml migrate version
go run ./cmd/server -c config.local.yaml migrate down 1
```

3. **启动前端**：

```bash
cd web
pnpm install
pnpm dev
```

访问 `http://localhost:5173`（Vite 自动将 `/api` 代理到 `http://127.0.0.1:8080`）。

## 运行测试

```bash
# 契约一致性测试 + PG/MySQL 迁移成对校验
cd backends/go
go test ./...

# 端到端集成测试（内嵌 PostgreSQL，测试单租户与多租户完整流程）
RBAC_TEST_EMBEDDED_PG=1 go test -v ./test/integration/

# 使用指定 MySQL 空库运行同一套端到端集成测试
RBAC_TEST_DRIVER=mysql \
RBAC_TEST_DSN="root:pwd@tcp(127.0.0.1:3306)/rbac_test?charset=utf8mb4&parseTime=true&loc=UTC" \
go test -v ./test/integration/
```

前端构建与契约类型生成：

```bash
cd web
pnpm gen:api   # 从 contracts/openapi.yaml 重新生成 src/api/schema.d.ts
pnpm build     # 生成路由树 + TypeScript 校验 + Vite 打包
```

## 接入其他语言后端（Java / Python …）

1. 在 `backends/<lang>/` 下新建实现，读取 `db/migrations/{postgres,mysql}/` 初始化同一套表结构。
2. 按 `contracts/openapi.yaml` 实现所有路径、统一响应体、错误码（`x-error-codes`）和 `x-permission` 鉴权。
3. 将前端 `VITE_PROXY_TARGET`（开发）或 `deploy/nginx.conf`（生产）指向新后端即可无缝切换。

## 用 AI 派生新项目 / 新增模块

AI 在修改本仓库时会自动遵循根目录的 [AGENTS.md](AGENTS.md)（修改 `backends/go/`、`web/`、`db/` 前还需读取对应目录下的 `AGENTS.md`），并按需加载 `.agents/skills/` 中的专属 Skills：需求按 S / M / L 分级（`rbac-iterate`），M/L 级在 `docs/changes/` 留痕，收尾统一走 `rbac-verify` 验收（`node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`）。派生新项目或接入其他语言后端见 `rbac-derive-project`。新增模块的标准步骤为：

1. 更新 `contracts/openapi.yaml`（路径、模型、`x-permission`）。
2. 在 `db/migrations/postgres/` 与 `db/migrations/mysql/` 成对新增迁移脚本（建表 + 写入菜单与按钮权限）。
3. 后端在 `internal/model/`、`internal/module/<x>/`、`internal/router/` 中实现并注册路由。
4. 前端执行 `pnpm gen:api`，更新 `web/src/api/{types,index}.ts`（必要时在 `web/src/lib/icons.ts` 注册新图标），在 `web/src/features/<x>/` 与 `web/src/routes/_authenticated/<x>/` 新增页面。
5. 运行 `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`、Go `go vet ./... && go test -count=1 ./...`（含 `RBAC_TEST_EMBEDDED_PG=1` 集成测试）与前端 `pnpm build && pnpm lint` 验收。
