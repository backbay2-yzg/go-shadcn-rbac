# 3.4 三方登录 / OIDC 设计

## 1. 数据表（`000020`）
- `sys_user_social`：`id, tenant_id, user_id, provider, open_id, union_id, nickname, email, avatar, created_at, updated_at`。
- 唯一索引 `uk_sys_user_social_open (tenant_id, provider, open_id)`；普通索引 `idx_sys_user_social_user (tenant_id, user_id)`。

## 2. 安全流程
- `GET /public/oauth/{provider}/authorize` 生成 32 字节随机 `state` 与 PKCE `code_verifier`，以 `S256` 拼装 `code_challenge`，写入缓存 `oauth:state:<state>`（TTL 10 分钟）。
- `POST /public/oauth/{provider}/callback` 单次取出并删除 `state`；向提供商 `tokenUrl` 换取 `access_token`，请求 `userInfoUrl` 获取外部身份（OIDC `sub` 或 GitHub `id`）。
- 匹配策略：先查 `sys_user_social`；未绑定时若外部邮箱唯一匹配租户内启用用户则自动绑定；否则若租户开启 `security.register.enabled` 则按非管理员角色与额度自动建号；未开启则返回 `40001` 提示先登录并在个人中心绑定。
