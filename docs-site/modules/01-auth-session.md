# 4.1 登录认证、双令牌轮换与锁屏

> **一句话看懂**：为了做到 **“既不用每 15 分钟踢用户重新输密码，又能随时一键强踢违规员工”**，本系统采用企业级 **「短期 Access Token（15 分钟） + 长期 Refresh Token（7 天）双令牌单飞轮换 + Redis/内存即时吊销黑名单」** 机制，并内置跨标签页安全锁屏。

- **所属契约 Tag**：`public`、`auth`
- **核心代码位置**：`backends/go/internal/module/auth/`、`internal/service/session/`、`web/src/api/client.ts`、`web/src/features/auth/`

---

## 1. 生活类比：游乐园的“手环 + 换票凭证”

为什么不能只发一个有效期 7 天的 JWT Token？
- 如果只发 1 个 7 天 JWT，一旦员工电脑被盗或离职，JWT 天生是“离线验签”的，不加黑名单根本吊销不掉！
- 如果发 15 分钟 JWT 又没有自动续期，用户填表单填到一半被踢回登录页，肯定骂娘！

**双令牌（Dual Token）的优雅解法**：
- **Access Token（手环，15 分钟）**：进游乐园玩每个项目只需晃一下手环，极快；
- **Refresh Token（换票凭证，7 天）**：手环 15 分钟失效时，浏览器自动悄悄拿着凭证去售票处换一条**全新手环 + 全新凭证**（旧凭证立刻作废，叫**令牌轮换 Rotation**），用户完全无感知！
- **即时强踢（`sess:revoked:<sid>`）**：一旦管理员点强踢或改密，保安立刻把你的手环编号挂上黑名单，下一秒立刻生效！

---

## 2. 双令牌登录与「单飞无感刷新」UML 时序图

```mermaid
sequenceDiagram
    actor U as 用户浏览器 (Web)
    participant C as Axios client.ts
    participant A as Auth 中间件 & Handler
    participant S as Session Service (DB + Cache)

    U->>C: 输入租户编码 + 账号 + 密码点击登录
    C->>A: POST /api/v1/auth/login
    A->>S: 校验租户/锁定/验证码/bcrypt密码 -> 写 sys_user_session(存 SHA256(refresh))
    S-->>C: 返回 accessToken(15m) + refreshToken(7d) + mustChangePwd + mfaSetupRequired
    C-->>U: 存入 localStorage，加载 /auth/me 与 /auth/menus

    Note over C,S: 15 分钟后页面同时发出 3 个并发业务请求
    C->>A: 携带已过期 accessToken 请求列表
    A-->>C: 返回 HTTP 401 (code = 40101 TokenExpired)
    Note over C: 单飞锁(Single-Flight): 3 个请求共享同一个 refresh Promise！
    C->>A: POST /api/v1/auth/refresh { refreshToken }
    A->>S: 原子条件更新 WHERE id=? AND refresh_token_hash=? + 校验租户与用户状态
    alt 轮换成功
        S-->>C: 签发全新 accessToken + 全新 refreshToken (旧的立刻失效)
        C->>A: 自动携带新 accessToken 重放刚才那 3 个业务请求
        A-->>U: 200 OK (用户全程无感知!)
    else 已被强踢 / 过期 / 被窃取重放
        S-->>C: 返回 HTTP 401 (code = 40102 SessionInvalid)
        C-->>U: 立即清空本地 Token，强制跳转 /sign-in
    end
```

---

## 3. 会话生命周期状态机图

```mermaid
stateDiagram-v2
    [*] --> Active: 登录成功 创建 sys_user_session
    Active --> Active: 15m 令牌过期 -> 原子轮换新 RefreshToken
    Active --> Active: 业务请求 -> 节流更新 last_active_at (每分钟最多1次)
    Active --> LockedUI: 点击锁屏 (跨标签同步)
    LockedUI --> Active: 校验密码解锁
    Active --> Revoked: 主动登出 / 在线强踢 / 停用用户 / 重置密码 / 租户停用
    Active --> Expired: 超过 7 天 refreshTtl 未使用
    Revoked --> [*]: 写入 sess:revoked:<sid> 缓存黑名单 (立即拦截)
    Expired --> [*]
```

---

## 4. 关键机制与贴心细节

### ① 为什么刷新一定要“单飞（Single-Flight）”？
因为 Refresh Token 开启了**用一次就作废的轮换机制**！如果页面刚打开同时发了 3 个请求都遇到 `40101`，3 个请求各自并发调用 `/auth/refresh`，第 1 个成功后旧 Refresh Token 作废，第 2、3 个就会收到 `40102` 把用户误踢下线！`web/src/api/client.ts` 用共享 `refreshPromise` 锁住并发刷新，完美规避并发踩踏。

### ② 触发「会话批量吊销」的 5 种场景
- **本人主动登出**：吊销当前会话；
- **本人修改密码**：保留当前会话（`exceptSID = currentSID`），**自动踢掉其他所有设备**；
- **管理员重置密码 / 停用 / 删除用户**：传 `exceptSID = 0`，**立刻踢掉该用户全部在线设备**；
- **平台停用/删除/到期租户**：调用 `Session.RevokeTenant`，批量吊销整租户会话并通过 SSE 推送 `kick` 下线事件；
- **并发会话上限（`security.session.maxConcurrent`）**：租户可配置同一账号最多同时登录几台设备，超限时自动挤掉最早的旧会话。

### ③ 跨标签页安全锁屏（Lock Screen）
临时离开工位点顶栏「锁屏」：
- 前端通过浏览器 `localStorage` 的 `storage` 事件把锁屏状态瞬间同步到同一浏览器打开的所有标签页；
- 解锁调用 `POST /api/v1/auth/verify-password`（密码错误统一返回 `40103`，标记 `x-audit: false`）；
- **两个贴心边界处理**：① OAuth 三方登录且未设本地密码的用户，提示直接重新登录；② 平台管理员处于“模拟租户视角”时自动隐藏锁屏入口，改为提供“退出模拟”按钮。

::: details 概念小课堂：JWT 里面到底装了什么？它加密了吗？
**重要误区**：标准 JWT **只是 Base64 编码 + 防篡改签名，并不是加密**！任何人把你的 JWT 贴到 [jwt.io](https://jwt.io/) 都能直接看到里面的 `Payload`（所以本系统只在 JWT 里放 `tid`、`uid`、`sid`、`impersonated` 和过期时间，**绝不放密码、手机号等敏感信息**！）。它的安全保证在于“没有服务端 `jwt.secret` 密钥，黑客绝对伪造不出合法签名”。
:::

---

## 延伸阅读与权威参考

- **JWT 小白经典科普**：[阮一峰 — JSON Web Token 入门教程](https://www.ruanyifeng.com/blog/2018/07/json_web_token-tutorial.html)
- **JWT 调试工具与官网**：[jwt.io — Decode & Verify JWTs](https://jwt.io/)
- **Refresh Token Rotation 安全规范**：[OAuth 2.0 Security Best Current Practice (RFC 9700)](https://datatracker.ietf.org/doc/html/rfc9700)

搞懂了基础双令牌登录，下一篇看更高阶的安全认证全家桶：[4.2 验证码、密码策略、MFA 与 OAuth2/OIDC 三方登录](/modules/02-security-mfa-social)。
