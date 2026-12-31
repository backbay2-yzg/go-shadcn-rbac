# 1.3 5 分钟把项目跑起来

> **一句话看懂**：项目提供 **3 种启动方式**——只想最快看到效果用 **方式一（Docker 一键启动）**；想改代码边写边看用 **方式二（本地零安装内嵌数据库 `devpg`）**；已有自己的数据库就用 **方式三**。

---

## 0. 启动全景：先看懂哪几个端口会启动

```mermaid
flowchart LR
    B["你的浏览器"]
    subgraph DOCKER["方式一：Docker Compose"]
        NG["Nginx 前端容器<br/>http://localhost:3000"] -->|"代理 /api/*"| DGO["Go 后端容器<br/>:8080"]
        DGO --> DDB[("PostgreSQL / MySQL")]
        DGO --> DRED[("Redis")]
    end
    subgraph LOCAL["方式二/三：本地开发模式"]
        VITE["Vite 前端开发服<br/>http://localhost:5173"] -->|"代理 /api/*"| LGO["Go 后端<br/>127.0.0.1:8080"]
        LGO --> LDB[("内嵌 devpg / 自有库<br/>:5432 或 :3306")]
    end
    B -.->|"Docker 访问 3000"| NG
    B -.->|"本地开发访问 5173"| VITE
```

---

## 方式一：Docker Compose 一键启动（最省心，适合体验与演示）

不需要装 Go 和 Node.js，只要启动了 Docker Desktop，在**仓库根目录**执行一条命令即可拉起「数据库 + Redis + Go 后端 + 前端 Nginx」全套服务。

::: warning 注意 `JWT_SECRET` 必填要求
生产级 Compose 模板要求 `JWT_SECRET` 长度**不少于 32 个字符**（用来签发登录令牌，防止弱密钥上线）。
:::

::: code-group
```powershell [Windows PowerShell（PostgreSQL 默认）]
$env:JWT_SECRET = "replace-with-a-strong-secret-at-least-32-chars"
docker compose -f deploy/docker-compose.yml up -d --build
```

```bash [macOS / Linux（PostgreSQL 默认）]
JWT_SECRET="replace-with-a-strong-secret-at-least-32-chars" \
  docker compose -f deploy/docker-compose.yml up -d --build
```

```powershell [Windows PowerShell（切换 MySQL 8.0）]
$env:JWT_SECRET = "replace-with-a-strong-secret-at-least-32-chars"
docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.mysql.yml up -d --build
```

```bash [macOS / Linux（切换 MySQL 8.0）]
JWT_SECRET="replace-with-a-strong-secret-at-least-32-chars" \
  docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.mysql.yml up -d --build
```
:::

等待镜像构建与健康检查完成（首次约 1–3 分钟），打开浏览器访问：**`http://localhost:3000`**！

想体验**多租户模式**？加两个环境变量重启即可：

::: code-group
```powershell [Windows PowerShell（开启多租户）]
$env:JWT_SECRET = "replace-with-a-strong-secret-at-least-32-chars"
$env:TENANT_ENABLED = "true"
$env:TENANT_BASE_DOMAIN = "app.example.com"
docker compose -f deploy/docker-compose.yml up -d --build
```

```bash [macOS / Linux（开启多租户）]
JWT_SECRET="replace-with-a-strong-secret-at-least-32-chars" \
TENANT_ENABLED=true TENANT_BASE_DOMAIN=app.example.com \
  docker compose -f deploy/docker-compose.yml up -d --build
```
:::

停止并清理容器：
```bash
docker compose -f deploy/docker-compose.yml down
```

---

## 方式二：本地开发（推荐！零安装内嵌数据库 `devpg`）

改前端或后端代码时，推荐在本地跑 3 个终端窗口，改完保存立刻生效，还不用自己装 PostgreSQL：

### 终端 1：启动内嵌 PostgreSQL（数据持久在 `~/.rbac-dev-pg`）

```bash
cd backends/go
go run ./cmd/devpg
```

::: tip 首次运行下载加速
`devpg` 首次运行会自动下载对应系统的 PostgreSQL 精简包。如果国内下载慢，可先设置加速源再跑：
- **PowerShell**：`$env:RBAC_TEST_PG_REPO = "https://maven.aliyun.com/repository/public"; go run ./cmd/devpg`
- **Bash**：`RBAC_TEST_PG_REPO=https://maven.aliyun.com/repository/public go run ./cmd/devpg`
:::

### 终端 2：启动 Go 后端（自动建 33 张表 + 写初始种子数据）

```bash
cd backends/go
go run ./cmd/server serve
```

看到日志输出监听 `:8080` 且自动执行完 `000001`–`000026` 迁移即成功！

### 终端 3：启动 React 19 前端

```bash
cd web
pnpm install
pnpm dev
```

打开浏览器访问：**`http://localhost:5173`**（Vite 已自动把 `/api` 请求转发给 `http://127.0.0.1:8080`）。

---

## 方式三：使用自己已有的 PostgreSQL 或 MySQL

如果你电脑里已经装好了 PostgreSQL 15+ 或 MySQL 8.0+：

1. 在你的数据库里先手动建一个空库，名字叫 `rbac`（MySQL 请使用 `utf8mb4` 字符集）。
2. 复制 `backends/go/config.yaml` 为 `backends/go/config.local.yaml`（已在 `.gitignore` 中，不会被误提交）。
3. 修改 `database.driver` 与 `database.dsn`：

::: code-group
```yaml [config.local.yaml（PostgreSQL）]
database:
  driver: postgres
  dsn: "host=127.0.0.1 port=5432 user=postgres password=你的密码 dbname=rbac sslmode=disable TimeZone=UTC"
  migrationsDir: ../../db/migrations
  autoMigrate: true
```

```yaml [config.local.yaml（MySQL 8.0+）]
database:
  driver: mysql
  dsn: "root:你的密码@tcp(127.0.0.1:3306)/rbac?charset=utf8mb4&parseTime=true&loc=UTC"
  migrationsDir: ../../db/migrations
  autoMigrate: true
```
:::

4. 带上 `-c config.local.yaml` 启动后端，然后同样启动前端 `web`：

```bash
cd backends/go
go run ./cmd/server -c config.local.yaml serve
```

::: details 进阶：手动管理数据库迁移版本
默认 `autoMigrate: true` 会在启动时自动建表；你也可以用内置 CLI 手动查看或回滚迁移：
```bash
go run ./cmd/server migrate version   # 查看当前数据库迁移版本号
go run ./cmd/server migrate up        # 执行所有未跑过的迁移
go run ./cmd/server migrate down 1    # 安全回滚最近 1 个版本的迁移
```
:::

---

## 4. 首次登录与必体验清单

打开登录页后，使用默认平台超级管理员账号登录：

| 字段 | 默认值 | 说明 |
| :--- | :--- | :--- |
| **租户编码** | **留空**（若显示该输入框） | 留空代表进入平台默认租户 `id = 1`（`platform`） |
| **用户名** | `admin` | 拥有平台内置 `super_admin` 角色（全权限 `["*"]`） |
| **密码** | `admin123` | 生产环境上线后请立即修改密码！ |

登录成功后，建议按这个顺序点一遍，直观感受这套基座的威力：
1. **顶部命令面板**：按 `Ctrl + K`（macOS 为 `⌘ + K`），输入“用户”或“角色”秒切页面。
2. **中英双语 & 暗黑模式**：点击右上角语言图标切换 `English / 中文`，整个菜单、表格、字典甚至后端校验报错都会同步切语言！
3. **系统管理**：依次看看「用户管理」「角色管理（点开数据权限弹窗）」「部门管理（树形表格）」「菜单管理」「参数配置」「字典管理」。
4. **个人中心**：点右上角头像进入个人中心，可体验锁屏、改密、在线会话管理。
5. **想看可选模块（公告/站内信/定时任务/Codegen Studio）？** 下一篇和 [1.5 配置文件与功能开关](/getting-started/05-configuration) 会教你一行配置全部开启！

---

## 延伸阅读与遇到报错怎么办？

- 如果端口被占用、数据库连不上或 `pnpm install` 报错，直接查阅 [6.3 新手高频报错与 1 分钟排错 FAQ](/operations/03-faq)。
- **Docker Compose 官方文档**：[Docker Compose Overview](https://docs.docker.com/compose/)

系统跑起来后，我们一起来认认代码仓库的门牌号：[1.4 仓库目录地图与读码顺序](/getting-started/04-project-structure)。
