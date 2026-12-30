# 3.4 三方登录 / OIDC（模块 `social`）提案

- **迭代编号**：3.4（L 级，可选模块 `social`，默认关闭）
- **决策依据**：D11、D17

## 目标
提供零外部依赖的 OAuth2 + PKCE / OIDC 三方登录与个人账号绑定能力：
1. 优先支持标准 OIDC（覆盖 Google、Microsoft Entra、Keycloak、Okta 等）与 GitHub，架构可按配置扩展任意 OAuth2 提供商。
2. 租户隔离绑定表 `sys_user_social`（唯一约束 `(tenant_id, provider, open_id)`），`state` 与 PKCE `code_verifier` 存入缓存单次消费防 CSRF/重放。
3. 登录页动态展示已启用的三方登录入口，`/oauth/callback` 完成回调登录或绑定，个人中心展示已绑定账号并支持解绑。
