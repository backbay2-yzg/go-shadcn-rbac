# Technical Design: 未提交代码全量审查问题闭环整改

## 1. API Contract (`contracts/openapi.yaml`)

- **New `x-error-codes`**:
  - `40304: 当前角色要求开启多因素认证（MFA），请先前往个人中心完成绑定`
- **Schema Updates**:
  - `TokenPair` & `UserProfile`: 新增可选布尔字段 `mfaSetupRequired`（不加入 `required:`）。
  - 请求体与集合上界：
    - `LoginRequest.password` / `VerifyPasswordRequest.password` / `ChangePasswordRequest.oldPassword`: `maxLength: 72`（配合 bcrypt 72 字节限制，新密码类保持 `maxLength: 64`）
    - `RefreshRequest.refreshToken`: `minLength: 1, maxLength: 512`
    - `NoticeSave.content`: `maxLength: 65536`；`NoticeSave.attachmentIds`: `maxItems: 20`
    - `SysConfigSave.value` & `TenantConfigOverrideRequest.value`: `maxLength: 16000`
    - `NotifySendRequest.vars`: `maxProperties: 50`, `additionalProperties: { type: string, maxLength: 1000 }`
    - `UserUpdate.roleIds` & `UserUpdate.postIds`: `maxItems: 100`
    - `RolePermissionsUpdate.permissionIds` & `TenantPackageSave.permissionIds`: `maxItems: 2000`
  - `importUsers` (`POST /system/users/import`) multipart 表单新增可选字段 `deptId: { type: string }`。
- **Path-Item Parameter Hoisting**:
  - 将操作层 `IdPath` 统一提升至 path-item 层：`/auth/me/sessions/{id}`、`/monitor/jobs/{id}/run`、`/files/{id}/url`（保留操作层 `download` query 参数）、`/files/{id}/download`、`/files/{id}`、`/message/notices/{id}/read`。

## 2. Database & Migration Design (`db/migrations/{postgres,mysql}/000005..000026`)

保持既有迁移编号 `000003..000026` 不变，在 PG 15+ 与 MySQL 8.0+ 成对就地修正：

| Version | Table / Object | PostgreSQL 15+ | MySQL 8.0+ | Rollback (`.down.sql`) |
| :--- | :--- | :--- | :--- | :--- |
| `000005` | `sys_user` | 新增 `idx_user_tenant_email (tenant_id, email, deleted_at)` 与 `idx_user_tenant_phone (tenant_id, phone, deleted_at)` | 同左 | PG `DROP INDEX IF EXISTS ...;`；MySQL `DROP INDEX ... ON sys_user;` |
| `000008` | `sys_notice.content` | `TEXT NULL`（无变更） | 升级为 `MEDIUMTEXT NULL` | 随 `DROP TABLE` 清理 |
| `000010` | `sys_job_log` | 新增 `idx_job_log_started (started_at)` | 表内新增 `KEY idx_job_log_started (started_at)` | 随 `DROP TABLE` 清理 |
| `000017` | `sys_tenant*` | `.down.sql` 移除 `DROP COLUMN IF EXISTS` 中的 `IF EXISTS` | 已无 `IF EXISTS` | 确定性 `DROP COLUMN` |
| `000019` | `sys_notify_log.content` | `TEXT NULL`（无变更） | 升级为 `MEDIUMTEXT NULL` | 随 `DROP TABLE` 清理 |
| `000021` | `sys_user_session` / `sys_role` | 新增 `impersonated BOOLEAN NOT NULL DEFAULT FALSE`；`.down.sql` 移除 `IF EXISTS` 并删除 `impersonated` | 新增 `impersonated TINYINT(1) NOT NULL DEFAULT 0`；`.down.sql` 删除 `impersonated` | 成对 `DROP COLUMN` |
| `000025` | `sys_notify_{channel,template}` | `ADD COLUMN tenant_id` 后执行 `ALTER COLUMN tenant_id DROP DEFAULT`；移除冗余 `idx_sys_notify_template_tenant` | 同左 | `sys_role_permission` 仅删 `tenant_id <> 1 AND permission_id BETWEEN 5300 AND 5403`；移除已删冗余索引的 `DROP INDEX` |
| `000026` | `sys_dict_{type,data}`, `sys_storage_config`, `sys_file` | 3 表 `ADD COLUMN tenant_id` 后均执行 `ALTER COLUMN tenant_id DROP DEFAULT` | 同左 | `sys_role_permission` 仅删 `tenant_id <> 1 AND (permission_id BETWEEN 1500 AND 1503 OR permission_id BETWEEN 4200 AND 4203)`；删非平台 `sys_storage_config` 前先删其关联 `sys_file` |

## 3. Repo Config, Deploy & CI Design

- **Repo Hygiene**: 删除工作区泄露文件 `backends/go/uploads/`；`.gitignore` 忽略 `uploads/` 与 `backends/go/uploads/`；新增 `.dockerignore` 排除构建无关/敏感文件；新增 `.gitattributes` 统一 `* text=auto eol=lf` 并标注二进制扩展名。
- **Deploy**:
  - `deploy/nginx.conf`: 增加 `client_max_body_size 25m;` 与专用 `location = /api/v1/message/stream`（`proxy_buffering off`、`proxy_cache off`、`proxy_read_timeout 3600s`、`proxy_set_header Connection ''`）。
  - `deploy/docker-compose.yml`: 强制 `${JWT_SECRET:?Set JWT_SECRET (>=32 chars)}`；为 `backend` 挂载持久化卷 `rbac_uploads:/app/uploads`。
  - `deploy/docker-compose.mysql.yml`: `backend.depends_on: !reset` 清除禁用的 `postgres` 依赖。
- **CI (`.github/workflows/ci.yml`)**: Go 作业开启 `-race`；Web/Codegen 作业补充 `node --test tools/codegen/*.test.mjs`、`pnpm format:check`、`pnpm test:browser:install` 与 `pnpm test`。

## 4. Go Core & Business Modules Design (`backends/go/`)

- **Core Infrastructure & Security**:
  - `config.go`: 校验 `app.env` (`dev|prod`)、`snowflake.node` (`0..1023`)、生产环境禁止默认占位 JWT 密钥。
  - `tenant_plugin.go` & `ctxkit`: `WithTenant` 重置 skip 标记；未跳过租户的 `Table()` 调用 fail-closed；`setTenantInMap` 严格校验类型转换。
  - `netguard`: 非私有允许模式禁用代理环境变量，封禁 NAT64/Teredo/6to4，统一 `netip.ParseAddr` + `.WithZone("").Unmap()`。
  - `cache`: `memoryCache` 增加 65536 容量上限与安全前缀淘汰豁免，对齐 `Incr` TTL 语义；`redisCache.Keys` 去重过滤过期键。
  - `perm` / `session` / `middleware`: 新增 `MFAGuard` (`40304`) 并对 `Impersonated` 会话豁免；引入 `permver:global` O(1) 失效、`perm.GuardTargetUsers`/`CheckRoleEscalation` 公共边界校验、`tenantsvc` 版本化缓存与 `CheckAndLockUserQuotaTx` 行锁配额、`Audit` 有界异步写入器与 `job.StartScheduler` 优雅停机等待。
- **18 Business Modules**:
  - 角色防自我提权与子集校验（`role`）；脱敏只读保护 + 租户内非空联系唯一 + 行锁配额（`user`）；MFA 令牌哈希化、跨令牌累计限流、模拟态禁改 MFA 与自助注册防枚举（`auth`）；OAuth state 哈希化、跨态绑定校验与停用账号拦截（`social`）；流式上传、票据哈希化、公告附件 `DataScope` 与统一 `40400`（`file`/`notice`）；安全缓存键保护与 SQL 聚合优化（`monitor`）；SSE 关通道保护、租户通知/参数/字典/定时任务边界修复（`message`/`notify`/`sysconfig`/`tenant`/`job`/`dept`/`permission`/`public`）。

## 5. Codegen & Frontend Design (`tools/codegen/` & `web/`)

- **Codegen**: `dev-middleware.mjs` 加固 `Host`/CSRF 与执行互斥锁；`meta.mjs`/`spec.mjs`/`engine.mjs` 补齐冲突检测、权限号段连续性检查与防覆写；`templates.mjs` 修复字符串转义、类型校验与生成代码规范一致性。
- **Frontend**: `pnpm gen:api` 同步契约类型；新增 `ErrorCode.MFASetupRequired = 40304` 与刷新令牌竞态防护；加固双标签页锁屏状态同步；拆分常驻 `<InboxSSEStream />` 并按受限态门控查询；路由守卫统一拦截 `mustChangePwd || mfaSetupRequired`；抽取 `download.ts`/`simple-markdown.tsx`/`session.ts`/`format.ts`（`endOfDayToUTCISO` 按 `resolveTimeZone()` 对齐）；逐页修复表单校验、缓存刷新与权限按钮，全量 `pnpm format` 统一 LF。
