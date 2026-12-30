# 邮件 / 短信渠道模块规格（`notify`）

- **Status**: Living Baseline
- **Last Updated**: 2026-12-30
- **Code Locations**:
  - Contract: `contracts/openapi.yaml` (tag: `notify`)
  - Migrations: `db/migrations/{postgres,mysql}/000019_add_notify_module.{up,down}.sql`, `000025_tenant_notify.{up,down}.sql`
  - Go Backend: `backends/go/internal/module/notify/`, `backends/go/internal/pkg/notify/`
  - Web Frontend: `web/src/features/message/{templates,channels,send-logs}/`

## 1. 功能开关与权限
- 可选模块 `features.notify`（默认关闭，关闭时接口返回 `40400`，菜单隐藏）。
- 除 `/notify/*` 管理与发送接口外，依赖验证码下发的自助认证链路（`POST /api/v1/auth/send-code`、`POST /api/v1/auth/register`、`POST /api/v1/auth/reset-password`）同样声明 `x-feature: notify`；`notify` 未开启时前端应隐藏自助注册与找回密码入口，其他语言后端声明 `unsupportedFeatures: ["notify"]` 时可完整跳过整个通知与自助验证码链路。
- **全租户可用权限（`platform_only = FALSE`，已授权标准套餐 `package_id = 1`）**：
  - `5300..5303`（`/message/templates`，`message:template:{list,create,update,delete}`）
  - `5400..5403`（`/message/channels`，`message:channel:{list,create,update,delete}`）
  - `5500..5501`（`/message/send-logs`，`message:sendLog:{list,send}`）
- 平台仍可通过自定义租户套餐精细控制是否向某类租户开放「通知渠道」或「消息模板」菜单（例如基础套餐仅开放模板与日志、专业套餐开放自有短信/邮件渠道）。

## 2. 多租户数据模型与平台兜底继承

| Table | Scope | Soft Delete | Unique Indexes | Key Columns & Notes |
| :--- | :--- | :--- | :--- | :--- |
| `sys_notify_channel` | Tenant (`tenant_id`) | `deleted_at` (ms) | `(tenant_id, code, deleted_at)` | `channel_type` (`email`/`sms`), `driver`, AES-GCM `config_json`, `is_default`, `status` |
| `sys_notify_template` | Tenant (`tenant_id`) | `deleted_at` (ms) | `(tenant_id, code, locale, deleted_at)` | `channel_type`, `subject`, `content`, `sign_name`（模板级短信签名覆盖）, `provider_template_id`（云厂商外部模板 ID）, `status` |
| `sys_notify_log` | Tenant (`tenant_id`) | None | — | 脱敏后的发送审计日志（验证码 `code` 占位符强制替换为 `******`；MySQL `content` 使用 `MEDIUMTEXT NULL` 对齐 PG `TEXT NULL`） |

- **平台租户 `1` 作为默认兜底源**：内置 `default_email` / `default_sms` 渠道与 `auth_verify_email` / `auth_verify_sms` 双语验证码模板归属平台租户 `tenant_id = 1`。当 `tenant.enabled = false` 时所有流量均落入默认租户 `1`，零分支退化。
- **列表视图合并与安全脱敏**：
  - `GET /notify/templates`：普通租户返回「本租户模板 + 未被本租户占用的平台启用默认模板」，通过 `inherited`（平台默认只读）与 `overridden`（已覆盖平台默认，删除后自动恢复继承）标记状态。
  - `GET /notify/channels`：普通租户返回本租户渠道；对本租户尚无启用渠道的 `channelType`（`email` / `sms`），附加一条 `inherited: true` 的平台兜底只读项，且**强制清零** `host`/`port`/`username`/`from`/`accountSid`/`endpoint`/`signName`/`hasSecret`，杜绝泄露平台网关地址或凭证。
  - 普通租户对平台或跨租户 ID 发起 `PUT`/`DELETE` 统一经 `TenantScoped` 过滤返回 `40400`；普通租户允许直接删除自有默认渠道以回退平台兜底（平台租户保留禁止删除默认渠道的保护）。
- **发送解析优先级（`SendTemplate`）与变量边界**：
  - 模板：`当前租户 (code, locale)` → `平台 (code, locale)` → `当前租户 (code, 任意语言)` → `平台 (code, 任意语言)`（均限定 `status = 1`）；**若当前租户对精确 `(code, locale)` 已创建自有覆盖模板但设为停用（`status = 2`），则直接报错而不再静默回退至平台模板**（不同语言仍允许按跨语言顺序兜底）。
  - 渠道：`当前租户启用渠道（默认优先）` → `平台启用渠道（默认优先）` → `ConsoleDriver`。
  - 短信签名：`模板 signName` 优先，留空时继承当前命中渠道的 `signName`。
  - 变量与日志上界：`NotifySendRequest.vars` 限制最多 `50` 个键、单值最长 `1000` 字符；写入 `sys_notify_log` 前按 UTF-8 安全截断 `subject`（`200` 字符）与 `content`（`65000` 字符），且 MySQL 端 `sys_notify_log.content` 采用 `MEDIUMTEXT NULL` 避免发信后写日志报 `Error 1406`。

## 3. 驱动与安全
- `console`：零外部依赖，通过 `slog` 记录发送内容（含 `signName` 与 `providerTemplateId`），供本地开发与自动化测试使用。
- `smtp`：支持超时与上下文取消的 SMTP 客户端，拦截头字段 CR/LF 注入并 RFC 2047 编码非 ASCII 主题。
- `twilio`：调用 Twilio Messages REST API，经 `netguard` 校验目标主机防 SSRF。
- `aliyun` / `tencent`：支持自定义 HTTP 网关端点 + HMAC-SHA256 签名请求，经 `netguard` 校验目标主机防 SSRF，Payload 透传 `driver`、`signName`、`templateId`（对应 `providerTemplateId`）、`templateParams`（原始变量 Map）、`recipient` 与 `content`。
- 所有渠道密钥 JSON 使用 `security.EncryptString`（AES-256-GCM，密钥取自 `EffectiveEncryptionKey()`：`security.encryptionKey` 优先，留空回退域隔离派生的 `jwt.secret`）密文落库，接口仅返回 `hasSecret` 与非敏感字段。

## 4. 回归测试覆盖
- 驱动单测：`backends/go/internal/pkg/notify/notify_test.go`
- 集成测试：`backends/go/test/integration/notify_test.go`（`TestNotifyModule`、`TestNotifyMultiTenantScopingAndCloudSMS`）、`security_and_isolation_test.go`（`TestMultiTenantNewModulesIsolation`）
