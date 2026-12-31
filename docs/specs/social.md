# 三方登录 / OIDC 规格（`social`）

## 1. 功能开关与配置
- 可选模块 `features.social`（默认关闭，关闭时全部接口返回 `40400`）。
- 通过 `oauth.<key>` 配置启用一个或多个提供商（`type: oidc | github`，支持 `clientId`、`clientSecret`、`authUrl`、`tokenUrl`、`userInfoUrl`、`scopes`、`redirectUrl`、`enabled`）。

## 2. 接口清单（`x-feature: social`）
- `GET /api/v1/public/oauth/providers`：公开返回已启用的提供商列表。
- `GET /api/v1/public/oauth/{provider}/authorize`：生成 PKCE S256 授权地址与一次性 `state`；携带有效 `Authorization: Bearer` 令牌时生成绑定意图（`intent=bind`），否则生成登录意图（`intent=login`）。
- `POST /api/v1/public/oauth/{provider}/callback`：使用 `code` + `state` 完成三方登录，经 `auth.CompleteLogin` 统一执行停用校验、MFA 二次校验/强制绑定标记、并发会话策略与登录日志，返回会话令牌或 MFA 挑战（`mfaRequired` + `mfaToken`）。
- `GET /api/v1/auth/me/socials`：查询本人已绑定的三方账号。
- `POST /api/v1/auth/me/socials/{provider}/bind`：将授权回调账号绑定至当前登录用户。
- `DELETE /api/v1/auth/me/socials/{id}`：解绑本人指定的三方账号。

## 3. 安全不变量与回调守卫
- **`state` 哈希与一次性消费**：授权状态以 SHA-256 摘要作为缓存键（`oauth:state:<sha256(state)>`，TTL 10 分钟），消费时使用原子 `Cache.GetDel` 防止并发重放，并校验 `provider` 匹配。
- **`intent` 与主体强绑定**：
  - `Authorize` 携带 `Authorization: Bearer` 时校验 JWT 合法性、会话未吊销及租户有效，将 `intent="bind"`、`tenantId`、`userId` 写入状态载荷；
  - `Callback` 拒绝 `intent="bind"` 状态，防止绑定授权被滥用于登录；
  - `BindMine` 强制校验 `intent="bind"` 且 `st.TenantID` / `st.UserID` 与当前登录上下文完全一致，防止跨用户/跨租户 CSRF 绑定。
- **`redirectUri` 校验**：若提供商已配置 `redirectUrl`，客户端传入不同 `redirectUri` 直接拒绝；否则仅允许合法 `http`/`https` 地址（无用户信息段），且在 `server.corsOrigins` 非通配符 `"*"` 时限制必须命中允许的来源白名单。
- **邮箱自动关联与停用账号防护**：仅当 IdP 明确声明 `email_verified=true` 且租户内唯一匹配单账号时才允许自动关联；查询不过滤 `status=1`，若命中已停用账号直接返回 `40302`（防止借自助注册新建重复账号绕过封禁）；命中内置角色（`builtin=true`）或存在多账号冲突时拒绝自动关联并拒绝回退建号；最终登录前统一再次校验 `u.Status == 1`。
- **头像 URL 净化**：自动建号写入 `sys_user.avatar` / `sys_user_social.avatar` 前仅放行合法 `http`/`https` 且带非空 Host 的 URL，非法 Scheme 一律置空。
- **MFA 回调联动**：`Callback` 复用 `auth.CompleteLogin`，若账号已开启 MFA 则返回 `mfaRequired: true` 与一次性 `mfaToken`，前端回调页保留 `redirect` 并原地完成 `/auth/mfa/verify` 二次校验后建立会话；若角色强制 MFA 且尚未绑定，签发会话携带 `mfaSetupRequired: true` 交由 `MFAGuard` 引导至 `/profile`。
