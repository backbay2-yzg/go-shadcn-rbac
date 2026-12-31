# 1.5 配置文件、环境变量与功能开关

> **一句话看懂**：系统启动时默认读取 `backends/go/config.yaml`，并且支持用环境变量 `APP_*` 覆盖任意配置。更酷的是，所有扩展功能（多租户、公告、站内信、邮件短信、定时任务、MFA、三方登录等）都通过 **功能开关（Feature Flags）** 按需开启，**没开的模块一律“默认关闭”，菜单隐藏且接口直接返回 `40400`**。

---

## 1. 配置加载优先级（谁说了算？）

```mermaid
flowchart LR
    C1["1. 代码内置默认值<br/>(兜底)"] -->|"被覆盖"| C2["2. YAML 配置文件<br/>config.yaml 或 -c config.local.yaml"]
    C2 -->|"被覆盖"| C3["3. 环境变量 APP_*<br/>(Docker / 生产部署最常用)"]
    C3 --> FINAL["最终生效配置<br/>app.Cfg"]
```

- **本地开发**：复制 `backends/go/config.yaml` 为 `config.local.yaml`，通过 `-c config.local.yaml` 启动，避免污染 Git 里的默认文件。
- **生产部署（Docker / K8s）**：不用改文件，直接传 `APP_JWT_SECRET`、`APP_TENANT_ENABLED`、`APP_FEATURES` 等环境变量即可覆盖。

---

## 2. `config.yaml` 逐段小白解读

下面把 `backends/go/config.yaml` 的核心配置拆成大白话：

| 配置段 | 关键配置项 | 默认值 | 大白话含义与上线必改提醒 |
| :--- | :--- | :--- | :--- |
| **`app`** | `env` | `dev` | 运行环境：`dev`（开发）或 `prod`（生产）。**注意：`devtools` 只在 `dev` 下能开** |
| **`server`** | `addr` | `:8080` | 后端监听端口 |
| | `corsOrigins` | `["*"]` | 允许跨域访问的前端域名。注意：生产环境务必改为真实前端域名 |
| | `trustedProxies` | 空（不信任任何代理） | 经 Nginx 反向代理时需配代理 IP/网段，否则所有人 IP 都会显示为 Nginx 的 IP，且防止伪造 `X-Forwarded-For` |
| **`tenant`** | `enabled` | `false` | **多租户总开关**。`false` 时单企业模式；`true` 时开启多租户与套餐 |
| | `baseDomain` | `""` | 子域名识别根域名，如 `app.example.com`（访问 `acme.app.example.com` 自动识别租户 `acme`） |
| **`features`** | `notice`/`job`/... | 未声明即 `false` | 可选扩展模块开关，详见下文第 3 节 |
| **`database`** | `driver` / `dsn` | `postgres` | 支持 `postgres` 或 `mysql`；`autoMigrate: true` 启动自动建表 |
| **`redis`** | `addr` | `""` | **留空自动用进程内内存缓存**（零依赖）；多实例集群部署时填 `127.0.0.1:6379` 切 Redis |
| **`jwt`** | `secret` | 开发示例串 | JWT 签名密钥。注意：生产强制要求 ≥ 32 字符随机强密钥 |
| | `accessTtl` / `refreshTtl` | `15m` / `168h` | 短期访问令牌 15 分钟，长期刷新令牌 7 天（自动无感续期） |
| **`security`** | `loginMaxFailures` / `loginLockTime` | `5` / `15m` | 连续输错密码 5 次，自动锁定该账号 15 分钟 |
| | `encryptionKey` | `""` | AES-256-GCM 敏感密文加密密钥（存 S3/SMTP/MFA 密钥）。注意：生产建议独立配置，防止轮换 JWT 密钥后解不开旧密文 |
| | `allowPrivateOutbound` | `false` | SSRF 安全防护：默认禁止后端访问内网 IP。本地联调 MinIO 等内网服务时可临时改为 `true` |
| **`observability`** | `metricsEnabled` / `metricsToken` | `true` / `""` | 是否开放 Prometheus `/metrics` 指标。生产环境必须同时配 `metricsToken` 才对外暴露 |
| **`snowflake`** | `node` | `1` | 雪花 ID 机器号（`0–1023`），多机集群部署时每台后端分配不同数字防 ID 冲突 |

---

## 3. 功能开关（Feature Flags）全量表与 Fail-Closed 机制

什么是 **Fail-Closed（默认关闭 / 安全失败）**？
就像银行金库的门——如果断电或配置漏写了，门必须**自动锁死**，而不是敞开。本系统的 `featuresvc.Service` 对所有声明了 `x-feature` 的接口和菜单执行严格判定：

```mermaid
flowchart TD
    REQ["请求某个带 x-feature 的接口<br/>或加载带 feature 字段的菜单"] --> Q1{"feature 为空?"}
    Q1 -->|"是（核心功能）"| ALLOW["始终放行"]
    Q1 -->|"否"| Q2{"feature == 'tenant'?"}
    Q2 -->|"是"| T1{"tenant.enabled == true?"}
    T1 -->|"是"| ALLOW
    T1 -->|"否"| DENY["拒绝<br/>接口返回 40400 / 菜单隐藏"]
    Q2 -->|"否"| Q3{"feature == 'devtools'?"}
    Q3 -->|"是"| D1{"app.env == 'dev' 且<br/>features.devtools == true?"}
    D1 -->|"是"| ALLOW
    D1 -->|"否"| DENY
    Q3 -->|"否"| Q4{"features[name] == true?"}
    Q4 -->|"是"| ALLOW
    Q4 -->|"否（未配置或未知名称）"| DENY
```

### 全量可选功能开关一览表

| 开关名 | 控制哪些能力 | 平台专属？ | 开启方式 |
| :--- | :--- | :---: | :--- |
| **`tenant`** | 多租户管理、租户套餐、账号配额、租户模拟 | 是 | **以 `tenant.enabled: true` 为唯一来源**（忽略 `features.tenant`） |
| **`notice`** | 通知公告管理、已读回执、顶栏公告铃铛 | 否 | `features.notice: true` |
| **`message`** | 站内信收件箱 + 全局 SSE 实时事件流推送 | 否 | `features.message: true` |
| **`notify`** | 邮件/短信渠道、多语言模板、发送日志 + 自助注册与找回密码 | 否 | `features.notify: true` |
| **`mfa`** | 多因素认证（TOTP 动态码、恢复码、角色强制 MFA） | 否 | `features.mfa: true` |
| **`social`** | OAuth2 / OIDC 三方登录与个人账号绑定 | 否 | `features.social: true` + 配置 `oauth.*` |
| **`job`** | 定时任务管理与执行日志（带分布式锁） | 是 | `features.job: true` |
| **`server-monitor`** | 服务器 CPU/内存监控与缓存键查看/清理 | 是 | `features.server-monitor: true` |
| **`devtools`** | 在线 OpenAPI 文档页 + Codegen Studio 代码生成器 | 是 | 仅 `app.env: dev` 且 `features.devtools: true` |

### 一行开启全量体验模块（本地尝鲜推荐）

想一次性把所有好玩的功能都打开看看？你可以直接在 `config.local.yaml` 里写，或者直接用环境变量 `APP_FEATURES` 传进去：

::: code-group
```yaml [config.local.yaml 方式]
tenant:
  enabled: true

features:
  notice: true
  message: true
  notify: true
  mfa: true
  social: true
  job: true
  server-monitor: true
  devtools: true
```

```powershell [PowerShell 环境变量一键开启]
$env:APP_TENANT_ENABLED = "true"
$env:APP_FEATURES = "notice=true,message=true,notify=true,mfa=true,social=true,job=true,server-monitor=true,devtools=true"
go run ./cmd/server serve
```

```bash [Bash 环境变量一键开启]
APP_TENANT_ENABLED=true \
APP_FEATURES="notice=true,message=true,notify=true,mfa=true,social=true,job=true,server-monitor=true,devtools=true" \
  go run ./cmd/server serve
```
:::

::: details 概念小课堂：前端怎么知道后端开了哪些开关？
前端**不需要**重复配置一遍开关！每次打开网页时，前端会先请求公开接口 `GET /api/v1/public/config`，后端返回已开启的开关数组（例如 `features: ["notice", "message", "mfa"]`）。前端用 `useFeature('mfa')` 自动决定显示或隐藏按钮与入口，真正做到**前后端配置单一真相**。
:::

---

## 延伸阅读与权威参考

- **12 要素应用（为什么推荐环境变量管配置）**：[The Twelve-Factor App — 配置（中文）](https://12factor.net/zh_cn/config)
- **Feature Flags 工程实践**：[Martin Fowler — Feature Toggles（英文权威经典）](https://martinfowler.com/articles/feature-toggles.html)

恭喜完成「零基础入门篇」！接下来我们将进入系统的灵魂部分：[2.1 系统总体架构设计（C4 与分层视图）](/architecture/01-overview)。
