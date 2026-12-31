# 2.4 Go 后端框架设计（Gin + GORM）

> **一句话看懂**：本项目的 Go 后端没有使用花哨难懂的“黑魔法”或重量级微服务框架，而是用 **Gin（HTTP 路由）+ GORM（数据库操作）+ 显式依赖容器 `*app.App`** 搭出了一套极其清爽、易读、好测试的三层架构。

---

## 1. 启动装配与依赖容器（`*app.App`）

很多小项目喜欢用一堆全局变量（`global.DB`、`global.Redis`），结果代码一多就互相打架、单元测试根本没法并行跑。本项目把所有共享基础组件收拢进 **`internal/app/app.go` 的 `*app.App` 结构体**，通过构造函数显式注入，干净透明：

```mermaid
flowchart TB
    MAIN["cmd/server/main.go<br/>加载 config.yaml + APP_* 环境变量"] --> APP["核心依赖容器 *app.App"]

    subgraph INFRA["基础设施组件"]
        CFG["Cfg (*config.Config)<br/>全局配置"]
        DB["GORM DB (via db.From(ctx))<br/>含 tenant_plugin 自动隔离"]
        CACHE["Cache (Memory / Redis)<br/>统一 KV + SetNX + Incr 接口"]
        JWT["JWT 签发与校验器"]
        CAP["Captcha (SVG / Turnstile)"]
    end

    subgraph CORESVC["跨模块核心服务"]
        FEAT["Features (featuresvc)<br/>Fail-Closed 功能开关"]
        TEN["Tenants (tenantsvc)<br/>租户解析 + 配额事务锁"]
        CONF["Configs (configsvc)<br/>动态参数 + 密码策略"]
        PERM["Perm (perm)<br/>有效权限快照 + DataScope"]
        SESS["Session (session)<br/>双令牌轮换 + 即时吊销"]
        SSE["SSE Hub (sse)<br/>站内信/公告/强踢推送"]
        LOGS["OperLogs / APILogs<br/>有界异步日志写入器"]
    end

    APP --> INFRA
    APP --> CORESVC
    APP --> ROUTER["internal/router/router.go<br/>注册 18 个业务模块 Handler"]
```

::: warning 关键编码约定：`Routes(nil)` 零解引用规则
自动化测试 `TestRoutesMatchContract` 会在**不连数据库**的情况下调用 `router.Routes(nil)` 核对全部路由与契约是否匹配。因此每个模块的 `NewHandler(a)` 和 `NewService(a)` **只能保存 `a` 指针，绝不能在构造函数里访问 `a.Cfg` 或 `a.Cache`**！
:::

---

## 2. 业务模块标准三件套（Handler / Service / DTO）

在 `internal/module/<模块名>/` 下，标准业务模块（以 `internal/module/role/` 为标杆）统一拆为 3 个文件，各司其职、边界清晰：

```mermaid
flowchart LR
    REQ["HTTP 请求"] --> H["handler.go<br/>只负责接参数与回信封<br/>(httpx.JSON / httpx.Page)"]
    H -->|"传入 DTO"| S["service.go<br/>所有业务校验、事务、<br/>DataScope、缓存失效"]
    S <-->|"操作数据模型"| M["internal/model/<br/>GORM 结构体"]
    S -->|"返回错误用 errs.*"| H
    H --> RESP["标准 JSON 响应"]
```

- **`dto.go`**：只放请求入参（带 `binding` 校验标签）与返回出参结构体。
- **`handler.go`**：极度精简（通常每个接口只要 3–5 行代码！），全部复用 `internal/pkg/httpx`：
  - 绑参：`httpx.PageQuery[ListQuery](c)`、`httpx.JSON[Req](c)`、`httpx.ID(c)`
  - 响应：`httpx.Page(...)`、`httpx.Data(...)`、`httpx.Created(...)`、`httpx.Done(...)`
- **`service.go`**：真正的业务大脑——查库用 `db.From(ctx)`，事务用 `db.Tx(ctx, func(tx *gorm.DB) error { ... })`，报错统一返回 `errs.Biz` / `errs.Validation` / `errs.NotFound` / `errs.Conflict`。

---

## 3. GORM 模型基类与多租户自动隔离插件

### 3.1 四个通用组合基类（`internal/model/base.go`）

Go 语言没有继承，而是用“结构体嵌入”实现代码复用。33 张表根据自身特性像搭积木一样组合下面 4 个基类：

| 基类结构体 | 包含字段 | 作用与适用范围 |
| :--- | :--- | :--- |
| **`model.Base`** | `ID`, `CreatedAt`, `UpdatedAt` | 标准业务表使用；`BeforeCreate` 钩子自动生成雪花 ID |
| **`model.IDField`** | `ID` | 仅追加、不修改的表使用（如日志表、会话表、密码历史表） |
| **`model.SoftDelete`** | `DeletedAt (BIGINT, 默认 0)` | 毫秒时间戳软删除，删除时不真删行，防止历史日志引用断链 |
| **`model.TenantScoped`** | `TenantID (BIGINT)` | **26 张租户表必嵌！7 张全局表不嵌！** 是自动隔离插件的识别标记 |

### 3.2 GORM 多租户自动隔离插件（`tenant_plugin.go`）

手动在每条 SQL 里写 `WHERE tenant_id = ?` 是灾难的根源——只要漏写一处，A 公司就能看到 B 公司的机密数据！本基座在 GORM 底层注册了全局回调插件，彻底杜绝人为漏写：

```mermaid
flowchart TD
    OP["业务代码执行 GORM 增/删/改/查"] --> Q1{"ctx 是否标记了<br/>SkipTenant(ctx)?"}
    Q1 -->|"是（如平台跨租户统计）"| PASS["放行（不加租户条件）"]
    Q1 -->|"否"| Q2{"模型是否有 Schema?<br/>(是否用了裸 .Table())"}
    Q2 -->|"无 Schema (裸 .Table)"| ERR1["直接熔断报错<br/>db.ErrTenantMissing<br/>(Fail-Closed 防绕过!)"]
    Q2 -->|"有 Schema"| Q3{"模型是否嵌入了<br/>TenantScoped (含 tenant_id)?"}
    Q3 -->|"否（7 张全局表）"| PASS
    Q3 -->|"是（26 张租户表）"| Q4{"ctx 中是否有合法 TenantID?"}
    Q4 -->|"缺失"| ERR2["直接熔断报错<br/>db.ErrTenantMissing"]
    Q4 -->|"存在 (tid)"| INJECT["自动注入隔离<br/>Create: 自动写入 TenantID=tid<br/>Query/Update/Delete: 自动追加 WHERE tenant_id = tid"]
```

::: danger Go 后端 3 大避坑铁律
1. **严禁直接写 `db.From(ctx).Table("sys_user")`**！一定要用 `.Model(&model.User{})`，否则没有 Schema 会触发 Fail-Closed 直接报错。
2. **更新 `0`、`""`、`false` 等零值字段时**，必须用 `Updates(map[string]any{"status": 2, "visible": false})`，严禁传结构体（GORM 默认会忽略结构体中的零值字段）。
3. **异步协程 / 公开接口查租户表前**，必须显式调用 `ctxkit.WithTenant(ctx, tid)` 注入租户 ID。
:::

---

## 4. `internal/pkg/` 精选工具包速览

后端把可跨模块复用的纯工具沉淀在 `internal/pkg/`，避免到处造轮子：

| 包名 | 大白话职责 |
| :--- | :--- |
| **`httpx` / `resp` / `errs`** | 统一绑定请求参数、包装标准 JSON 信封、构造 17 种标准 5 位错误码 |
| **`query`** | 跨数据库分页 `Paginate`、跨方言模糊搜索 `Like`（PG 用 `ILIKE`，MySQL 用 `LIKE` 且自动转义 `%`/`_`） |
| **`validate` / `i18n`** | 自定义校验标签（`code`/`lowercode`/`slug`/`phone`/`locale`）+ 双语错误翻译 |
| **`idgen` / `types`** | 雪花算法分布式 ID 生成器 + 自动序列化为 JSON 字符串的 `types.ID` |
| **`security` / `netguard`** | AES-256-GCM 密文加解密、bcrypt 密码哈希、出站防 SSRF 网络卫士 |
| **`storage` / `notify` / `oauth` / `totp` / `captcha`** | 纯 Go 零重依赖实现的 S3/本地存储、SMTP/短信、OAuth2/OIDC、TOTP、SVG 验证码驱动 |

::: details 概念小课堂：什么是「依赖注入（Dependency Injection）」？
如果把 `UserService` 比作一名厨师，厨师做菜需要锅（数据库）和调料（缓存）。“全局变量”就像整个厨房所有厨师共抢同一口锅；而“依赖注入（`NewService(app)`）”则是开业前给每个厨师配齐专属工具包——不仅互不干扰，写测试时还能轻松把“真数据库”换成“测试内嵌数据库”！
:::

---

## 延伸阅读与权威参考

- **Gin Web 框架官方文档**：[Gin Web Framework（中文文档）](https://gin-gonic.com/zh-cn/docs/)
- **GORM 官方文档**：[GORM — Go ORM 库（中文指南）](https://gorm.io/zh_CN/docs/)
- **GORM 插件与回调机制**：[GORM — 编写插件](https://gorm.io/zh_CN/docs/write_plugins.html)

看完后端“后厨”，下一篇我们走进现代化的 React 19 前端“大堂”：[2.5 React 19 前端框架设计](/architecture/05-frontend-framework)。
