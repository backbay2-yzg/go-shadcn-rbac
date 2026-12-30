# 多因素认证 MFA（TOTP）规格（`mfa`）

## 1. 功能开关、权限与存储安全

- 可选模块 `features.mfa`（默认关闭，未开启时接口返回 `40400`）。
- 权限：`1109` `system:user:resetMfa`（重置用户 MFA，已授权标准套餐 `package_id = 1`）。
- 密钥与恢复码哈希均经 `security.EncryptString`（AES-256-GCM）密文持久化于 `sys_user_mfa`，模型敏感字段标记 `json:"-"`。
- 接口：`POST /auth/mfa/verify`、`GET /auth/me/mfa`、`POST /auth/me/mfa/setup`、`POST /auth/me/mfa/enable`、`POST /auth/me/mfa/disable`、`POST /system/users/{id}/mfa/reset`。

## 2. 角色强制 MFA 拦截（`40304` `MFAGuard`）与租户模拟协同

- 当 `features.mfa` 开启且用户任一启用角色的 `require_mfa = true`、但用户尚未启用 MFA 时：
  - `TokenPair` 与 `GET /auth/me` 返回 `mfaSetupRequired: true`；
  - 后端受保护路由在 `Permission -> PasswordGuard -> MFAGuard` 链路中拦截所有非白名单接口并返回 `403 / 40304`（白名单仅含 `getCurrentUser`、`getCurrentMenus`、`logout`、`changePassword`、`verifyPassword`、`getMyMFAStatus`、`setupMyMFA`、`enableMyMFA`）；
  - 前端路由守卫与 `client.ts` 运行时拦截强制引导至 `/profile`，受限态门控非白名单查询防止弹窗风暴；启用或关闭 MFA 成功后立即刷新权限缓存（`Perm.BumpCurrent`）与前端 `authStore.load()` 解锁。
- **租户模拟视角豁免与防劫持**：`sys_user_session.impersonated` 持久化记录模拟会话并透传至 JWT `Impersonated` Claim；`MFAGuard` 与 `auth.Me`（`mfaSetupRequired` 强制 `false`）对模拟会话自动豁免避免锁死平台管理员，同时 `setupMyMFA`、`enableMyMFA`、`disableMyMFA` 拒绝模拟态操作，防止篡改或劫持租户管理员 MFA。

## 3. 安全护栏与 OAuth MFA 闭环

- **按用户维度限流锁定**：统一使用 `mfa:user:fail:<tid>:<uid>` 对 `verifyMFALogin`、`enableMyMFA`、`disableMyMFA` 累计失败次数并触发锁定（`42900`），杜绝反复重登刷 `mfaToken` 爆破 6 位 TOTP；登录挑战令牌按 `mfa:login:<sha256(mfaToken)>` 哈希存储防缓存监控泄露。
- **原子 TOTP 防重放**：`mfa:step:<tid>:<uid>:<step>` 使用原子 `cache.SetNX` 记录已消费时间步；`verifyMFALogin` 先校验用户启用态再消费 TOTP 时间步或恢复码，并使用当前请求的真实 IP/UA 记录会话与登录日志。
- **禁止已启用态静默重置密钥**：当用户已开启 MFA 时，`setupMyMFA` 与 `enableMyMFA` 拒绝覆盖现有密钥（须先经有效密码/验证码关闭）；`enableMyMFA` 在数据库事务内完成落库与状态校验。
- **禁止自重置 MFA**：`POST /system/users/{id}/mfa/reset` 严禁操作者重置自身（`targetUserID == selfID`），重置成功后同步清理该用户的 MFA 缓存键并调用 `Perm.BumpCurrent`。
- **OAuth 登录 MFA 二次验证**：`POST /public/oauth/{provider}/callback` 命中已开启 MFA 的用户时返回 `{ mfaRequired: true, mfaToken }`；前端 `OAuthCallback` 先缓存 `savedRedirect` 再渲染 TOTP / 恢复码验证表单调用 `POST /auth/mfa/verify` 完成登录。
