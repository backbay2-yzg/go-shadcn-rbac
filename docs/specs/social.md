# 三方登录 / OIDC 规格（`social`）

## 1. 功能开关与配置
- 可选模块 `features.social`（默认关闭，关闭时全部接口返回 `40400`）。
- 通过 `oauth.<key>` 配置启用一个或多个提供商（`type: oidc | github`，支持 `clientId`、`clientSecret`、`authUrl`、`tokenUrl`、`userInfoUrl`、`scopes`、`redirectUrl`、`enabled`）。

## 2. 接口清单（`x-feature: social`）
- `GET /api/v1/public/oauth/providers`：公开返回已启用的提供商列表。
- `GET /api/v1/public/oauth/{provider}/authorize`：生成 PKCE S256 授权地址与一次性 `state`。
- `POST /api/v1/public/oauth/{provider}/callback`：使用 `code` + `state` 完成三方登录，签发 JWT 会话令牌。
- `GET /api/v1/auth/me/socials`：查询本人已绑定的三方账号。
- `POST /api/v1/auth/me/socials/{provider}/bind`：将授权回调账号绑定至当前登录用户。
- `DELETE /api/v1/auth/me/socials/{id}`：解绑本人指定的三方账号。
