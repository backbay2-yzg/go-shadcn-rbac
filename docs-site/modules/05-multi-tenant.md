# 4.5 多租户与套餐配额体系

> **一句话看懂**：多租户就像**一栋智能写字楼**——你可以用开关 `tenant.enabled: false` 把整栋楼当成自己一家的独栋办公楼（业务代码零分支）；也可以一键打开 `tenant.enabled: true`，立刻同时出租给 A 公司、B 公司、C 公司，每家独立账号、独立套餐、独立账号配额、数据死死隔离，平台管理员还能在审计记录下“一键切换视角”远程协助排查问题！

- **所属契约 Tag**：`tenant`（开关 `x-feature: tenant`，以 `tenant.enabled` 为唯一真相）
- **核心代码位置**：`backends/go/internal/module/tenant/`、`internal/service/tenantsvc/`、`internal/infra/db/tenant_plugin.go`

---

## 1. 登录前「多租户识别」防枚举流程图

用户打开登录页时还没登录，系统怎么知道他是哪家公司的员工？前端会自动调用 `GET /api/v1/public/tenant/resolve?host=<location.host>`：

```mermaid
flowchart TD
    OPEN["用户打开登录页"] --> CALL["调用 GET /public/tenant/resolve?host=当前域名"]
    CALL --> R1{"1. subdomain 识别<br/>当前域名是 baseDomain 下<br/>非 www 一级子域名?"}
    R1 -->|"例如 acme.app.example.com"| MATCH{"查库匹配租户 'acme'<br/>且启用未过期?"}
    MATCH -->|"命中可用租户"| HIDE["返回 matched=true + 租户品牌(Logo/名称/副标题)<br/>前端隐藏租户编码输入框!"]
    MATCH -->|"不存在/停用/过期"| NONE["返回 matched=false (统一口径防枚举!)<br/>前端展示租户编码输入框(留空=平台租户)"]
    R1 -->|"未匹配子域名"| NONE
    HIDE --> LOGIN["用户输入账号密码登录 -> 后端校验并写入 JWT tid"]
    NONE --> LOGIN
    LOGIN --> AFTER["登录完成后: 后续全部接口租户 ID 仅取自 JWT!<br/>严禁信任前端传入的任何 tenantId 参数!"]
```

---

## 2. 一键创建新租户：单事务自举流程图

平台管理员新建一个客户公司（比如 `acme` 科技有限公司）后，系统不需要管理员手工去建一堆初始数据，而是在**单个数据库事务内全自动完成 4 步自举**：

```mermaid
flowchart LR
    T1["1. 写入 sys_tenant<br/>校验保留编码与套餐有效性"] --> T2["2. 自动创建租户根部门<br/>sys_dept (parent_id=0)"]
    T2 --> T3["3. 创建内置租户管理员角色<br/>code='tenant_admin'<br/>builtin=true · data_scope='all'"]
    T3 --> T4["4. 创建初始管理员账号<br/>关联根部门与 tenant_admin 角色"]
```

---

## 3. 账号配额（`max_users`）并发防超卖机制

很多 SaaS 商业模式按“企业最多建 50 个账号”收费。如果租户刚好有 49 个账号，两个管理员同一毫秒并发点“新增用户”，普通的 `COUNT(*)` 校验会被并发穿透变成 51 个！

本基座在 `tenantsvc.CheckAndLockUserQuotaTx` 用了极精准的**数据库行锁 + 先慢算后加锁**设计：

```mermaid
sequenceDiagram
    participant REQ as 并发创建用户 / 导入 / 自助注册
    participant SVC as User / Auth Service
    participant DB as Database (Tx)

    Note over SVC: 1. 先在事务外完成耗时的 bcrypt 密码哈希 (不占锁!)
    SVC->>DB: 2. 开启事务 BEGIN
    SVC->>DB: 3. SELECT * FROM sys_tenant WHERE id = tid FOR UPDATE (锁住该租户行!)
    SVC->>DB: 4. 算有效配额: tenant.max_users > 0 ? tenant.max_users : package.max_users
    SVC->>DB: 5. 统计该租户未删除用户数 COUNT(*)
    alt current + delta > quota
        DB-->>SVC: 回滚事务，返回 40001“租户账号配额已满”
    else 配额充足
        SVC->>DB: 6. INSERT INTO sys_user (...) & COMMIT 释放行锁
    end
```

---

## 4. 平台「租户模拟视角（Impersonation）」与安全护栏

当客户反馈“我这边某页面报错了”时，平台管理员可以在租户列表点 **「切换视角」**（`POST /api/v1/tenant/tenants/:id/impersonate`）直接以该租户管理员身份进入排查，无需向客户要密码：

1. **原令牌无损暂存**：前端把平台管理员自己的 Token 暂存在当前标签页的 `sessionStorage('rbac.impersonate.returnTokens')`，顶部显示醒目横幅提示「当前处于租户模拟视角」与「退出模拟」按钮；
2. **全程带审计与会话标记**：新建会话写入 `sys_user_session.impersonated = true`，刷新令牌时也会把 `Impersonated` 透传到新 JWT；
3. **防锁死 + 防劫持双重规则**：
   - 自动豁免 `40303`（强制改密）与 `40304`（强制绑定 MFA），避免平台运维一进去就被卡死在改密页；
   - **严禁**在模拟态调用 `setupMyMFA` / `enableMyMFA` / `disableMyMFA`，防止平台管理员误改或劫持客户的个人 MFA 密钥！

---

## 5. 租户停用 / 到期联动清理

当平台停用、删除租户，或定时任务 `tenant.expire` 扫描到租户超过 `expire_at`：
1. 调用 `Tenants.Invalidate(ctx, tid)` 立刻失效租户信息与域名解析缓存；
2. 调用 `Session.RevokeTenant(ctx, tid, sseHub)` 批量吊销该租户所有在线会话、写入 `sess:revoked:<sid>` 并经 SSE 实时推送 `kick` 强制下线；
3. 尚未失效的旧请求经过 `TenantGuard` 中间件直接返回 **`40301`**。

::: details 概念小课堂：关闭 `tenant.enabled: false` 时，多租户代码会不会拖慢系统？
完全不会！因为所有 26 张租户表里 `tenant_id` 默认就是 `1`，关掉开关后：
- 所有登录直接落入租户 `1`；
- `tenant` 相关菜单和接口全部自动隐藏/返回 `40400`；
- 业务代码里**一行 `if tenantEnabled` 分支都不用写**，将来哪天公司业务壮大想卖 SaaS 版本了，把配置里的 `tenant.enabled` 改成 `true`，零重构瞬间变身多租户平台！
:::

---

## 延伸阅读与权威参考

- **多租户架构白皮书**：[AWS — SaaS Tenant Isolation Strategies](https://docs.aws.amazon.com/whitepapers/latest/saas-architecture-fundamentals/tenant-isolation.html)
- **PostgreSQL / MySQL 行级锁 `SELECT FOR UPDATE`**：[PostgreSQL 官方文档 — Explicit Locking](https://www.postgresql.org/docs/current/explicit-locking.html)

接下来我们进入后 5 篇基础能力与企业级扩展模块手册：[4.6 动态参数、租户化字典与国际化（i18n）](/modules/06-config-dict-i18n)。
