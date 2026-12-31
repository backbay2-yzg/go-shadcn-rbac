# 5.6 接入 Java / Python / Node.js 等其他语言后端

> **一句话看懂**：因为本基座坚持 **「前端零后端框架耦合 + 唯一 OpenAPI 契约 + 纯 SQL 双库迁移」**，你可以把 `backends/go/` 当成官方参考答案，在 `backends/java/` 或 `backends/python/` 自由实现一套全新后端——**切换时前端不用改一行业务代码，只需要改一行代理转发地址！**

---

## 1. 多语言后端无缝替换架构图

```mermaid
flowchart LR
    WEB["React 19 前端 (完全不动!)<br/>web/"] --> PROXY{"代理目标切换 (只需改 1 行!)<br/>开发: VITE_PROXY_TARGET<br/>生产: deploy/nginx.conf proxy_pass"}

    PROXY -->|"默认"| GO["backends/go/<br/>(Gin + GORM 参考实现)"]
    PROXY -.->|"替换选项 A"| JAVA["backends/java/<br/>(Spring Boot + MyBatis-Plus)"]
    PROXY -.->|"替换选项 B"| PY["backends/python/<br/>(FastAPI + SQLAlchemy)"]
    PROXY -.->|"替换选项 C"| NODE["backends/node/<br/>(NestJS + Prisma)"]

    CONTRACT["共同遵守唯一契约<br/>contracts/openapi.yaml + docs/specs/*.md"] -.-> GO
    CONTRACT -.-> JAVA
    CONTRACT -.-> PY
    CONTRACT -.-> NODE

    DB[("复用同一套 33 张表纯 SQL 迁移<br/>db/migrations/{postgres,mysql}/")]
    GO --> DB
    JAVA --> DB
    PY --> DB
    NODE --> DB
```

---

## 2. 接入新语言后端的 4 步标准路线

### 第 1 步：直接复用 `db/migrations/`（零重设计数据库）
- **Java (Spring Boot)**：直接用 **Flyway** 或 **Liquibase** 加载 `db/migrations/{postgres,mysql}/*.up.sql`；
- **Python (FastAPI)**：用 **Alembic** 或简单启动脚本按序执行 `.up.sql`；
- **唯一要求**：雪花 ID 必须在应用层生成并序列化为 **JSON 字符串**；所有时间读写 **UTC**；所有租户表在 ORM 拦截器（如 MyBatis-Plus 的 `TenantLineInnerInterceptor`）实现 **Fail-Closed 多租户自动注入**！

### 第 2 步：按 `contracts/openapi.yaml` 实现核心接口与统一协议
你必须严格对齐 4 个协议细节（详见 [2.2 契约优先与统一通信协议](/architecture/02-contract-first)）：
1. 固定响应信封 `{ code, message, data, requestId, errors? }`（新增也返回 HTTP `200` + `code: 0`）；
2. 17 个 5 位错误码 `HHHNN` 完全一致（尤其是 `40101` 触发前端无感刷新、`40102` 触发登出、`40000` 附 `errors[]`、`40303`/`40304` 触发受限态跳 `/profile`、`40400` 隐藏越权与关闭开关）；
3. 严格执行中间件顺序与功能/数据权限公式（`角色并集 ∩ 租户套餐` + 5 级 `DataScope`）；
4. 认证双令牌轮换与 `sess:revoked:<sid>` 即时吊销黑名单。

### 第 3 步：可选模块按需裁剪（`unsupportedFeatures`）
不需要一口气把 `notice`/`job`/`server-monitor`/`message`/`notify`/`social`/`mfa` 全部重写一遍！
- 根据决策 **D11**：核心无 `x-feature` 的接口**所有后端必须实现**；
- 暂不打算实现的可选特性模块（比如 `job`、`social`），只需：
  1. 在 `GET /api/v1/public/config` 的 `features` 数组里**不包含**它；
  2. 对所有属于该开关的接口路径统一返回 **`HTTP 404` + `{ code: 40400 }`**；
  3. 在你的契约一致性测试中通过 `unsupportedFeatures` 显式声明跳过该特性（参考 `backends/go/internal/router/contract_test.go` 的做法）。

### 第 4 步：改 1 行配置无缝切换前端流量

::: code-group
```bash [本地开发切换（web/.env.local）]
# 把 Vite 代理指向你的 Java/Python 后端端口（例如 Spring Boot 8081）
VITE_PROXY_TARGET=http://127.0.0.1:8081
```

```nginx [生产部署切换（deploy/nginx.conf）]
location /api/ {
    proxy_pass http://your-java-or-python-backend:8081;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```
:::

---

## 3. 新后端上线前的 6 维契约验收清单

用 Go 参考实现的集成测试思路，验证你的新后端是否 100% 达标：
- [ ] 登录 → `40101` 令牌过期 → `/auth/refresh` 单飞轮换 → 强踢返回 `40102` 全链路通过；
- [ ] 切换 `tenant.enabled = false / true`，验证单/多租户无分支与跨租户数据零泄漏；
- [ ] 套餐收缩取消权限后，租户内角色自动丧失对应菜单与接口访问权；
- [ ] 5 级 `DataScope`（`all`/`dept_and_child`/`dept`/`self`/`custom`）列表与单条越权均返回 `40400`；
- [ ] `Accept-Language: en-US` 与 `zh-CN` 校验错误双语切换正常；
- [ ] 切换 PostgreSQL 15+ 与 MySQL 8.0+ 行为完全等价。

---

开发实战篇已全部打通！最后一大章带你把系统稳稳送上生产服务器，并配齐排错宝典与术语字典：[6.1 Docker Compose 与 Nginx 生产部署](/operations/01-docker-deploy)。
