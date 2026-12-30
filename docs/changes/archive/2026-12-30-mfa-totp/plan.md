# 3.5 MFA TOTP（模块 `mfa`，M 级）实施计划

## 目标
提供零外部依赖的 RFC 6238 TOTP 多因素认证（可选模块 `features.mfa`，默认关闭）：
1. `internal/pkg/totp` 实现 HMAC-SHA1 6 位动态口令（30s 窗口、±1 周期容差）、`otpauth://` URI 与 8 组一次性恢复码。
2. 迁移 `000021` 新增 `sys_user_mfa`（密钥与恢复码哈希经 AES-256-GCM 密文存储）、`sys_role.require_mfa` 及管理员重置权限 `1109`（`system:user:resetMfa`）。
3. 登录二次校验流程：已绑定 MFA 的账号在密码校验后返回 `mfaRequired: true` 与一次性 `mfaToken`，经 `POST /auth/mfa/verify` 换取正式令牌；支持个人中心绑定/解绑、角色强制策略与管理员重置。
