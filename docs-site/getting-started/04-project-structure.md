# 1.4 仓库目录地图与读码顺序

> **一句话看懂**：打开一个企业级项目最怕“文件太多不知道从哪看起”。记住本仓库的黄金结构——**契约在 `contracts/`、表结构在 `db/`、后端在 `backends/go/`、前端在 `web/`、文档与规则在 `docs/` 与 `AGENTS.md`**。

---

## 1. 仓库根目录全景地图

```text
rbac-project/
├─ AGENTS.md                  # 全局工程宪法（架构 7 条铁律 + S/M/L 迭代分级）
├─ README.md                  # 仓库总览与常用命令
├─ Makefile                   # 一键快捷命令（测试、构建、启动、文档预览）
│
├─ contracts/                 # 【唯一事实来源】接口契约
│  └─ openapi.yaml            # OpenAPI 3.1.0（18 个模块 / 161 个接口 / 118 条路径）
│
├─ db/                        # 【数据库层】双库成对 SQL 迁移与权限种子
│  ├─ AGENTS.md               # 数据库编写规范
│  └─ migrations/
│     ├─ postgres/            # PostgreSQL 15+（000001..000026，共 52 个 up/down 文件）
│     └─ mysql/               # MySQL 8.0+（与 PG 严格同编号、同文件名、成对存在）
│
├─ backends/                  # 【后端层】支持多语言并存，当前参考实现为 Go
│  └─ go/
│     ├─ AGENTS.md            # Go 后端开发规范
│     ├─ config.yaml          # 默认开发配置（支持 config.local.yaml 覆盖）
│     ├─ cmd/
│     │  ├─ server/           # 主程序入口（serve 启动 / migrate 迁移）
│     │  └─ devpg/            # 零安装内嵌 PostgreSQL 开发工具
│     ├─ internal/
│     │  ├─ app/              # 全局依赖容器 *app.App
│     │  ├─ config/           # 配置加载与环境变量覆盖
│     │  ├─ infra/            # 基础设施：db（GORM + 租户插件）、cache（内存/Redis）
│     │  ├─ middleware/       # 17 层 HTTP 中间件（鉴权/审计/租户/权限/限流等）
│     │  ├─ model/            # GORM 数据模型（与 33 张表一一对应）
│     │  ├─ service/          # 跨模块核心服务（perm/session/tenantsvc/configsvc/sse 等）
│     │  ├─ module/           # 18 个业务模块（每个模块 dto + service + handler）
│     │  ├─ router/           # 唯一路由表 router.go + 契约硬校验 contract_test.go
│     │  └─ pkg/              # 通用工具包（httpx/query/errs/validate/storage/totp 等）
│     └─ test/integration/    # 内嵌 PG / MySQL 端到端集成测试
│
├─ web/                       # 【前端层】React 19 + Vite + TanStack + shadcn/ui
│  ├─ AGENTS.md               # 前端开发规范
│  ├─ vite-plugin-codegen.ts  # 开发态 Codegen Studio Vite 插件
│  └─ src/
│     ├─ api/                 # schema.d.ts（自动生成）+ types.ts + index.ts + client.ts
│     ├─ components/pro/      # 10 个企业级 Pro 通用组件（表格/弹窗/表单字段/树选择）
│     ├─ features/            # 业务页面实现（auth/system/tenant/files/message/monitor...）
│     ├─ routes/              # TanStack Router 文件路由与 403 守卫
│     ├─ hooks/               # 6 个核心自定义 Hook
│     ├─ stores/              # Zustand 全局状态（认证、多标签页、锁屏）
│     ├─ i18n/                # zh-CN / en-US 双语词典
│     └─ lib/                 # 图标注册、错误处理、格式化与安全下载
│
├─ tools/codegen/             # 【开发效率工具】纯 Node 22 全栈代码生成引擎（CLI + Studio）
├─ deploy/                    # 【运维部署】Dockerfile、Nginx 配置、Docker Compose（PG/MySQL）
├─ docs/                      # 【内部工程文档】架构决策 ADR、12 份活规格 specs/、变更归档 changes/
├─ docs-site/                 # 【本教程文档站】VitePress 零基础官方中文教程
└─ .agents/                   # 【AI 工程护栏】6 个专属 Skills + preflight.mjs 静态预检脚本
```

---

## 2. 小白读代码的黄金顺序（绝不迷路）

看大型项目**千万不要从第一行文件按字母顺序硬啃**！按照“**先看地图 → 再看合同 → 最后追一条完整请求**”的路线，15 分钟就能建立全景感：

```mermaid
flowchart TD
    S1["第 1 步：看契约合同<br/>contracts/openapi.yaml<br/>搞清有哪些接口、入参出参、权限码"] --> S2["第 2 步：看数据表与模型<br/>backends/go/internal/model/models.go<br/>一眼看清 33 张表的字段和含义"]
    S2 --> S3["第 3 步：看请求入口总控<br/>backends/go/internal/router/router.go<br/>看清 17 层中间件怎么串联路由"]
    S3 --> S4["第 4 步：精读 1 个标杆后端模块<br/>backends/go/internal/module/role/<br/>(dto.go -> handler.go -> service.go)"]
    S4 --> S5["第 5 步：精读 1 个标杆前端页面<br/>web/src/features/system/roles/<br/>看清请求、表格、弹窗与权限按钮怎么配合"]
```

### 为什么推荐从「角色管理（`role`）」模块入手读代码？
因为 `internal/module/role/` 是整个仓库的**官方标杆范式模块**：
- 它既有标准的增删改查（CRUD），又有 CSV 导出、权限树分配、5 级数据权限分配、角色成员分配，还用到了缓存失效（`Perm.BumpCurrent`）和防越权校验；
- 看懂了 `role` 的前后端代码，其余 17 个模块的代码结构几乎**一模一样**，举一反三立刻看懂全站！

---

## 3. 仓库里的三套文档分别给谁看？

新手常常疑惑：为什么根目录同时有 `docs/`、`docs-site/` 和各个目录的 `AGENTS.md`？它们各司其职：

| 位置 | 定位 | 适合什么时候看 |
| :--- | :--- | :--- |
| **`docs-site/`（你正在看的本站）** | **面向人类的零基础教程手册**（小白文 + 图示 + 外链） | 学习原理、查表关系、照着做实战、排查报错 |
| **`docs/specs/*.md` & `docs/decisions.md`** | **精简权威活规格 & 架构决策记录（ADR）** | 需要核对某个模块精确的边界条件、不变量或技术选型结论时 |
| **`AGENTS.md`（根目录及各子目录）** | **写给开发者与 AI 编程助手的硬性开发宪法** | 准备动手改代码、提 PR、或让 AI 帮你新增模块前必读 |

::: details 概念小课堂：什么是 `internal/` 目录（Go 专属特权）？
在 Go 语言里，只要文件夹命名为 `internal`，Go 编译器就会强制规定：**只有它父目录里的代码才能 import 它，外部项目禁止引用**。这就像酒店的“员工专用通道”，保证了系统内部实现细节不会被外部随便耦合。
:::

---

## 延伸阅读与权威参考

- **Go 项目布局约定**：[Go 官方 — Organizing a Go module](https://go.dev/doc/modules/layout)
- **OpenAPI 规范**：[OpenAPI Specification 官方文档](https://swagger.io/specification/)

认清目录结构后，下一篇我们彻底搞懂系统的“总控仪表盘”：[1.5 配置文件、环境变量与功能开关](/getting-started/05-configuration)。
