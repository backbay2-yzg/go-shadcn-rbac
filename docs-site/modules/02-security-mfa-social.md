# 4.2 验证码、密码策略、MFA 与 OAuth2/OIDC 三方登录

> **一句话看懂**：面向互联网开放的后台系统不能只靠“静态密码”裸奔。本基座提供企业级全套增强安全认证——**动态触发图形验证码 / Turnstile、密码复杂度与过期强制改密（`40303`）、手机动态码 MFA / TOTP（`40304`）、以及安全的 OAuth2 / OIDC PKCE 三方登录与自助注册找回**。

- **所属契约 Tag**：`public`、`auth`、`mfa`（开关 `features.mfa`）、`social`（开关 `features.social`）、自助注册/找回（开关 `features.notify`）

---

## 1. 图形验证码与 Cloudflare Turnstile（`40104`）

通过租户动态参数 `security.captcha.mode` 灵活切换 3 种模式（无需改代码重启）：
- **`off`**（默认）：开箱即用不打扰；
- **`afterFailures`**：同一个账号连续输错 `security.captcha.afterFailures` 次（默认 2 次）后，才自动要求输入验证码（兼顾正常用户体验与防撞库！连续错 5 次直接锁定返回 `42900`）；
- **`always`**：每次登录都必须过验证码。

驱动支持双实现：默认使用**零外部依赖内置 SVG 图形验证码**（答案写缓存一次性消费防重放）；配置 `security.turnstileSecret` 后自动切为 **Cloudflare Turnstile** 无感人机验证。验证码错误或过期统一返回 **`40104`**。

---

## 2. 密码安全策略与「受限态双重守卫」（`40303` / `40304`）

租户可通过 4 个动态参数精细控制密码强度，且在「新增用户、管理员重置密码、本人改密」三处统一强制执行：
- `security.password.minLength`：最小长度
- `security.password.requireComplexity`：要求大小写字母 + 数字 + 特殊字符组合
- `security.password.maxAgeDays`：密码最长有效天数（超期强制改密）
- `security.password.historyCount`：禁止复用最近 N 次旧密码（查 `sys_user_password_history`）

当用户触发「强制改密」或「角色强制 MFA 但未绑定」时，系统进入 **受限态（Restricted Mode）**：

```mermaid
stateDiagram-v2
    [*] --> Normal: 正常登录且状态合规
    [*] --> MustChangePwd: 管理员重置密码 / 密码超期
    [*] --> MustSetupMFA: features.mfa开启 且 角色require_mfa=true 且 未绑定

    MustChangePwd --> MustChangePwd: 访问非白名单接口 -> 后端 PasswordGuard 返回 40303
    MustChangePwd --> Normal: 跳转 /profile 完成改密 (白名单放行)

    MustSetupMFA --> MustSetupMFA: 访问非白名单接口 -> 后端 MFAGuard 返回 40304
    MustSetupMFA --> Normal: 跳转 /profile 扫码绑定 TOTP 并验证成功

    note right of MustSetupMFA
      平台管理员模拟租户会话(impersonated=true)
      自动豁免 40303/40304 防锁死，
      且禁止在模拟态修改对方 MFA!
    end note
```

---

## 3. 多因素认证 MFA / TOTP 完整时序图（`features.mfa`）

**什么是 TOTP（基于时间的一次性密码，RFC 6238）？**
就是你在手机上装一个 **Google Authenticator / Microsoft Authenticator / 1Password** 扫一下二维码，每 30 秒离线算出一个 6 位动态数字。即使黑客偷走了你的账号和密码，没有你手机上的 6 位动态码依然登不进去！如果手机丢了，还可以用绑定时生成的**一次性恢复码**应急登录。

```mermaid
sequenceDiagram
    actor U as 用户 (手机装 Authenticator)
    participant W as Web 前端
    participant API as 后端 Auth & MFA Service
    participant C as Cache & DB (sys_user_mfa)

    U->>W: 输入账号 + 密码登录
    W->>API: POST /api/v1/auth/login
    API->>C: 密码通过 -> 检查 sys_user_mfa.enabled == true
    API->>C: 生成一次性挑战令牌，存 mfa:login:<sha256(mfaToken)>
    API-->>W: 返回 { mfaRequired: true, mfaToken } (尚未签发正式会话)
    W-->>U: 展示 6 位 TOTP 验证码 / 恢复码输入框

    U->>W: 输入手机上的 6 位动态码
    W->>API: POST /api/v1/auth/mfa/verify { mfaToken, code }
    API->>C: 1. 检查 mfa:user:fail:<tid>:<uid> 防爆破限流 (42900)
    API->>C: 2. 校验用户启用态 + AES-GCM 解密密钥验证 TOTP
    API->>C: 3. 原子 SetNX mfa:step:<tid>:<uid>:<step> 防 30s 内重放
    API->>C: 4. 签发正式双令牌并记录真实 IP/UA 登录日志
    API-->>W: 返回 { accessToken, refreshToken } 登录成功!
```

**MFA 模块的 4 条安全铁律**：
1. 失败限流按 **`userID` 维度**统计，杜绝反复重登刷 `mfaToken` 暴力枚举 6 位数字；
2. 已启用 MFA 时禁止静默重新 `setup` 覆盖密钥（必须先验证密码/动态码关闭）；
3. 管理员重置他人 MFA（`system:user:resetMfa`）**严禁重置自己**；
4. 密钥与恢复码哈希均经 **AES-256-GCM 密文落库**。

---

## 4. OAuth2 / OIDC 三方登录与账号绑定（`features.social`）

支持配置多个标准 **OIDC** 或 **GitHub** 登录源，全程强制采用最安全的 **PKCE S256 + 一次性哈希 `state`（`Cache.GetDel` 防并发重放）**：

```mermaid
sequenceDiagram
    actor U as 用户浏览器
    participant W as Web 前端
    participant API as 后端 Social Module
    participant IDP as 三方身份源 (GitHub / OIDC)

    U->>W: 点击“使用 GitHub 登录”(或在个人中心点“绑定”)
    W->>API: GET /api/v1/public/oauth/github/authorize (绑定态带 Bearer Token)
    API->>API: 生成 PKCE verifier/challenge + 随机 state<br/>写缓存 oauth:state:<sha256(state)> 含 intent(login/bind)
    API-->>W: 返回三方授权 URL
    W->>IDP: 浏览器跳转授权页面，用户点击同意
    IDP-->>W: 回调 /oauth/callback?code=xxx&state=yyy
    W->>API: 登录调 POST /public/oauth/github/callback<br/>(绑定调 POST /auth/me/socials/github/bind)
    API->>API: 原子 GetDel 消费 state，严格校验 intent 与操作主体匹配
    API->>IDP: 后端携 code + PKCE verifier 换取用户信息
    API->>API: 复用 auth.CompleteLogin (同样过停用/MFA/并发会话策略!)
    API-->>W: 返回正式会话令牌 或 { mfaRequired, mfaToken }
```

**三方登录的两道关键防绕过设计**：
- **意图（`intent`）强绑定**：绑定态生成的 `state` 绝对不能拿去当登录用，反之亦然，且绑定时强制校验 `state` 里的 `tenantId`/`userId` 与当前登录人完全一致，彻底杜绝跨站 CSRF 绑定攻击。
- **邮箱自动关联防封禁绕过**：仅当三方明确声明 `email_verified = true` 且本租户内唯一匹配单个非内置角色用户时才自动关联；若命中已停用账号直接返回 **`40302`**，绝不帮被封禁用户悄悄建新号绕过封禁！

---

## 5. 自助注册与找回密码（归属 `features.notify`）

由于自助注册与忘记密码需要通过邮件或短信发送一次性验证码，它们的接口（`POST /auth/send-code`、`/auth/register`、`/auth/reset-password`）统一声明 `x-feature: notify`：
- 当 `features.notify = false` 时，前端自动隐藏登录页的“注册”和“忘记密码”入口；
- 自助注册还额外受租户参数 `security.register.enabled`（默认 `false`）以及租户 `max_users` 账号配额控制。

::: details 概念小课堂：什么是 OAuth 2.0 和 PKCE？
- **OAuth 2.0**：就像你住酒店给泊车小弟一张“只能开车门不能开后备箱的代客钥匙”——你授权 GitHub 告诉本系统“这是张三”，但你不用把 GitHub 密码告诉本系统！
- **PKCE（读作 pixy）**：传统授权码（`code`）在浏览器跳转时可能被恶意软件截胡。PKCE 相当于出发前先出了一道只有你自己知道谜底（`code_verifier`）的谜题（`code_challenge`），最后换用户信息时必须对上谜底才给换，彻底防截胡！
:::

---

## 延伸阅读与权威参考

- **OAuth 2.0 小白神作**：[阮一峰 — OAuth 2.0 的四种方式](https://www.ruanyifeng.com/blog/2019/04/oauth-grant-types.html)
- **PKCE 安全扩展标准**：[IETF RFC 7636 — Proof Key for Code Exchange (PKCE)](https://datatracker.ietf.org/doc/html/rfc7636)
- **Cloudflare Turnstile 官方文档**：[Cloudflare Turnstile Docs](https://developers.cloudflare.com/turnstile/)
- **OWASP MFA 最佳实践**：[OWASP — Multifactor Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Multifactor_Authentication_Cheat_Sheet.html)

进门（认证）全搞懂了，接下来看整个系统最核心的“进门后能看啥、能改啥”：[4.3 RBAC 功能权限与 5 级数据权限](/modules/03-rbac-permissions)。
