# 2.1 系统总体架构设计（C4 与分层视图）

> **一句话看懂**：传统开源后台往往把前后端、数据库方言、甚至某个特定编程语言绑死在一起；本基座用 **「一份 OpenAPI 合同 + 一套双库迁移 SQL」** 作为中间脊梁，让前端、后端、数据库像“乐高积木”一样自由插拔替换。

---

## 1. C4 上下文架构图（谁在使用这个系统？）

在软件工程中，**C4 模型**的第一层（Context 上下文图）用来把整个系统当成一个盒子，先看清“谁和它打交道，它又连了哪些外部系统”：

```mermaid
flowchart TB
    PADMIN["平台超级管理员<br/>管理租户/套餐/全局菜单/定时任务"]
    TADMIN["租户管理员<br/>管理本企业用户/角色/部门/数据"]
    USER["普通员工<br/>日常业务操作/个人中心/站内信"]

    subgraph SYS["RBAC 管理系统基座"]
        WEB["前端 Web SPA<br/>(React 19 + Vite + Nginx)"]
        API["后端 API 服务<br/>(Go 参考实现 / 可替换为 Java·Python)"]
        DB[("关系型数据库<br/>PostgreSQL 15+ 或 MySQL 8.0+")]
        CACHE[("缓存引擎<br/>Redis 7 或 进程内内存")]
    end

    OAUTH["外部 OAuth2 / OIDC<br/>(GitHub / 企业身份源)"]
    OSS["对象存储 S3 / BYOS<br/>(AWS S3 / MinIO / OSS / COS / R2)"]
    NOTIFY["通知通道<br/>(SMTP 邮件 / Twilio / 阿里云 / 腾讯云短信)"]
    OBS["监控采集<br/>(Prometheus / 链路追踪系统)"]

    PADMIN --> WEB
    TADMIN --> WEB
    USER --> WEB
    WEB -->|"HTTPS JSON / SSE"| API
    API <--> DB
    API <--> CACHE
    API -.->|"可选 social"| OAUTH
    API -.->|"可选 S3 驱动"| OSS
    API -.->|"可选 notify"| NOTIFY
    OBS -.->|"抓取 /metrics"| API
```

---

## 2. 系统逻辑分层架构图

把上面的 `WEB` 和 `API` 拆开看内部，整个系统呈清晰的 **五层架构**，每一层只和相邻层打交道，绝不越级乱耦：

```mermaid
flowchart TB
    subgraph L1["1. 接入与展示层 (web/)"]
        R1["TanStack Router 路由与 403/受限态守卫"]
        R2["Pro CRUD 通用组件 + shadcn/ui + 双语 i18n"]
        R3["TanStack Query + Axios 单飞无感刷新拦截器"]
        R1 --> R2 --> R3
    end

    subgraph L2["2. 唯一契约脊梁 (contracts/openapi.yaml)"]
        C1["OpenAPI 3.1.0 (161 接口 / 18 Tag / 17 错误码)"]
        C2["前端自动生成 schema.d.ts · 后端 6 维契约硬校验"]
    end

    subgraph L3["3. 接口与中间件管道层 (backends/go/internal/router & middleware)"]
        M1["接入防护: RequestID · Trace · Locale · Metrics · CORS · IP黑名单 · 限流"]
        M2["认证授权: Feature · Auth · Audit · TenantGuard · Permission · PasswordGuard · MFAGuard"]
        M1 --> M2
    end

    subgraph L4["4. 业务与领域服务层 (internal/module & service)"]
        S1["18 个业务模块 (Handler -> Service -> DTO)"]
        S2["跨模块核心服务: perm(权限/DataScope) · session · tenantsvc · configsvc · featuresvc · sse"]
        S1 <--> S2
    end

    subgraph L5["5. 数据与基础设施层 (internal/infra & db/migrations)"]
        D1["GORM + tenant_plugin 自动租户注入 (Fail-Closed)"]
        D2["PostgreSQL / MySQL 成对纯 SQL 迁移 (33 张表)"]
        D3["统一 Cache 接口 (Memory / Redis) + 存储/通知驱动"]
    end

    L1 <--> L2
    L2 <--> L3
    L3 --> L4 --> L5
```

---

## 3. 贯穿全局的「7 条架构铁律」

这套基座之所以能做到既安全又好维护，是因为在根目录 `AGENTS.md` 写死了 7 条不可逾越的铁律（所有代码和自动化测试都在强制守护它们）：

| 编号 | 架构铁律 | 通俗解释（为什么必须这样？） |
| :---: | :--- | :--- |
| **1** | **先改契约，再写代码** | 像盖房子先画图纸：所有接口先改 `contracts/openapi.yaml`，再生成前端类型、实现后端逻辑，杜绝前后端口头对接口扯皮 |
| **2** | **统一响应信封与 5 位错误码** | 成功失败都长一个样 `{code, message, data, requestId, errors?}`，错误码前 3 位直接对应 HTTP 状态码（如 `40101` 一看就知道是 `401` 令牌过期） |
| **3** | **雪花 ID 字符串化 + UTC 时间** | JavaScript 的 `Number` 最大只能精确表示 16 位整数，雪花 ID 有 19 位，直接传数字前端会丢失精度变成错 ID！时间全用 UTC ISO 8601，按用户时区前端渲染 |
| **4** | **统一 `camelCase` 与分页格式** | JSON 字段全小驼峰，分页固定 `page`/`pageSize` 与 `{items, total, page, pageSize}`，空数组必为 `[]` 而非 `null` |
| **5** | **多租户硬隔离与零分支降级** | 26 张租户表统一带 `tenant_id`，关掉多租户时全落入租户 `1`；登录后租户 ID 只认 JWT，严禁信任前端传来的租户参数 |
| **6** | **功能权限交并集 + 5 级 DataScope** | 有效权限 = 角色并集 ∩ 租户可见权限（含套餐）；数据权限同时保护列表查询和单条 `GET/PUT/DELETE`，越权直接回 `40400` 防探测 |
| **7** | **PostgreSQL / MySQL 双库等价** | 禁止在业务里写方言原生 SQL；每次迁移必须成对提供 PG 与 MySQL 的 `.up.sql` / `.down.sql`，并由自动化测试守护 |

---

## 4. 关键架构决策记录（ADR 精粹）

在软件工程中，**ADR（Architecture Decision Record，架构决策记录）** 用来回答“当初为什么选 A 不选 B”。本仓库在 `docs/decisions.md` 记录了 17 条核心决策，挑 5 条小白最常问的解读：

1. **为什么多租户选「共享表 + `tenant_id`」，而不是“每家租户独立建库”？**
   独立建库运维成本极高（100 个客户就要维护 100 个数据库连接池与迁移）；共享表配合 GORM 自动注入插件 + Fail-Closed 熔断，既安全又轻量，而且能实现 `tenant.enabled = false` 时业务代码**零分支切换**。
2. **为什么权限用自研权限码（如 `system:user:create`），而不是引入复杂的 Casbin 引擎？**
   后台管理系统的权限核心是「菜单树 + 按钮码 + 租户套餐 + 5 级部门数据范围」，自研模型数据结构直白、配合版本号缓存只需 O(1) 查询，任何语言后端（Go/Java/Python）都能 100% 等价复现。
3. **为什么只做「核心 + 可选功能开关」，不把工作流、BI 报表塞进基座？**
   基座的目标是“干净、好派生、易维护”，工作流/报表等重业务强绑定具体行业场景，应留给基于本基座派生出的具体业务项目去实现。
4. **为什么代码生成器用纯 Node 22 + `module.yaml`，不做“在线读数据库表生成”？**
   契约优先架构下，表结构、接口、前端表单是三位一体的；以声明式 `module.yaml` 为源头，一次就能同时产出 OpenAPI + PG/MySQL 双迁移 + Go + React + 集成测试，还能带 SHA-256 校验一键撤销！
5. **为什么从第一天就内置双语国际化（i18n）？**
   后期补国际化的改造工作量往往是初期的 10 倍，提前把 `Accept-Language`、`i18n_key` 和国际电话格式铺好，出海或双语客户场景开箱即用。

::: details 概念小课堂：什么是 C4 模型与 ADR？
- **C4 模型**：由 Simon Brown 提出的软件架构绘图方法，把系统像地图缩放一样分为 4 层——Context（上下文）、Containers（容器）、Components（组件）、Code（代码），避免一张图画满几百个框谁也看不懂。
- **ADR（架构决策记录）**：一份极简表格或小文档，把团队做过的技术选型（背景、结论、取舍）记下来，防止半年后新人问“为啥当年这么写？”没人答得上来。
:::

---

## 延伸阅读与权威参考

- **C4 架构建模法**：[The C4 model for visualising software architecture（官方站点）](https://c4model.com/)
- **ADR 架构决策记录**：[Architecture Decision Records (ADR) 指南](https://adr.github.io/)
- **分层架构思想**：[Martin Fowler — PresentationDomainDataLayering](https://martinfowler.com/bliki/PresentationDomainDataLayering.html)

理解了全局蓝图，下一篇我们看最核心的“通信脊梁”：[2.2 契约优先与统一通信协议](/architecture/02-contract-first)。
