# Technical Design: Notify Templates & Channels Tenant Scoping + Cloud SMS Fields

## 1. API Contract (`contracts/openapi.yaml`)

All 10 existing `/notify/*` endpoints keep their exact `METHOD`, `path`, `operationId`, `x-permission`, and `x-feature: notify` (no new routes, no new error codes). Operation summaries are updated to reflect tenant-scoped management with platform fallback.

### Updated DTO Schemas

- **`NotifyChannel`** (adds `inherited`):
  - `inherited: boolean` (`required`) — `true` when the row is a read-only platform default fallback channel shown because the current tenant has no enabled channel of that `channelType`. For `inherited: true` rows, `host`, `username`, `from`, `accountSid`, `endpoint`, `signName` are empty strings, `port` is `0`, and `hasSecret` is `false`.
- **`NotifyTemplate`** (adds `signName`, `providerTemplateId`, `inherited`, `overridden`):
  - `signName: string` (`required`) — Template-level SMS signature override (blank inherits channel `signName`).
  - `providerTemplateId: string` (`required`) — Cloud SMS provider audited template ID (e.g. Aliyun `SMS_123456789` / Tencent template ID).
  - `inherited: boolean` (`required`) — `true` when inherited from platform tenant (`1`) without a tenant override.
  - `overridden: boolean` (`required`) — `true` when this tenant-owned template overrides an active platform template with the same `(code, locale)`.
- **`NotifyTemplateSave`** (adds optional `signName`, `providerTemplateId`):
  - `signName: string` (`maxLength: 64`)
  - `providerTemplateId: string` (`maxLength: 128`)

## 2. Database & Seed Design (`db/migrations/{postgres,mysql}/000025_tenant_notify`)

### Schema Changes
- **`sys_notify_channel`**:
  - Add `tenant_id BIGINT NOT NULL DEFAULT 1`
  - Replace `uk_sys_notify_channel_code` -> `(tenant_id, code, deleted_at)`
  - Add `idx_sys_notify_channel_tenant` -> `(tenant_id, channel_type, is_default)`
- **`sys_notify_template`**:
  - Add `tenant_id BIGINT NOT NULL DEFAULT 1`
  - Add `sign_name VARCHAR(64) NOT NULL DEFAULT ''`
  - Add `provider_template_id VARCHAR(128) NOT NULL DEFAULT ''`
  - Replace `uk_sys_notify_template_code_locale` -> `(tenant_id, code, locale, deleted_at)`
  - Add `idx_sys_notify_template_tenant` -> `(tenant_id, code, locale)`

### Permission & Package Seed Updates
- `UPDATE sys_permission SET platform_only = FALSE WHERE id BETWEEN 5300 AND 5403;`
- Idempotently insert `(1, permission_id)` into `sys_tenant_package_permission` for `5300..5403`.
- `.down.sql` reverses permissions (`sys_role_permission`, `sys_tenant_package_permission`, `sys_permission.platform_only = TRUE`), deletes `tenant_id <> 1` rows from `sys_notify_template` / `sys_notify_channel`, drops new indexes/columns, and recreates the `000019` global unique indexes.

## 3. Go Backend Design (`backends/go/`)

- **Models (`internal/model/models.go`)**:
  - Move `NotifyChannel` and `NotifyTemplate` into the tenant-scoped section and embed `TenantScoped`.
  - Add `SignName string` and `ProviderTemplateID string` to `NotifyTemplate`.
- **Drivers (`internal/pkg/notify/notify.go`)**:
  - Extend `Message` with `SignName string`, `ProviderTemplateID string`, and `TemplateParams map[string]string`.
  - `WebhookSMSDriver` (`aliyun`/`tencent`): resolve `signName = msg.SignName || d.cfg.SignName`; include `signName`, `templateId` (when non-empty), `templateParams` (when non-empty), `recipient`, and `content` in the HMAC-signed JSON payload.
  - `ConsoleDriver`: include `signName` and `providerTemplateId` in structured log fields.
- **Notify Module (`internal/module/notify/notify.go`)**:
  - Remove `requirePlatform(ctx)` from channel & template CRUD methods; rely on GORM `TenantScoped` automatic `tenant_id` filtering and assignment.
  - `ListChannels`:
    - Platform tenant: returns platform's own channels (`inherited: false`).
    - Regular tenant: returns tenant's own channels (`inherited: false`) plus sanitized read-only platform fallback channel (`inherited: true`) for any `channelType` (`email`, `sms`) where the tenant has no enabled channel.
  - `DeleteChannel`:
    - Platform tenant keeps guard preventing deletion of a default channel.
    - Regular tenant may delete its own default channel so it can cleanly revert to platform fallback.
  - `ListTemplates`:
    - Platform tenant: SQL-filtered paginated list (`inherited: false, overridden: false`).
    - Regular tenant: merges tenant's matching templates (`inherited: false, overridden: matches active platform (code, locale)`) with non-owned matching active platform templates (`inherited: true, overridden: false`), sorted by `code, locale`, then paginates.
  - `CreateTemplate` / `UpdateTemplate`:
    - Reject CR/LF/NUL control characters in `signName` and `providerTemplateId`.
    - Scoped strictly to current tenant via `db.From(ctx)`.
  - `SendTemplate`:
    - Template lookup priority: `(tid, code, loc)` -> `(platform, code, loc)` -> `(tid, code, any)` -> `(platform, code, any)` (only `status = 1`).
    - Channel lookup priority: `(tid, channelType, status=1, is_default DESC)` -> `(platform, channelType, status=1, is_default DESC)` -> `console`.
    - Passes resolved `SignName` (`tpl.SignName` else channel `cfg.SignName`), `ProviderTemplateID`, and raw `req.Vars` (`TemplateParams`) to driver, while redacting sensitive keys in `sys_notify_log`.

## 4. Frontend Design (`web/`)

- Run `pnpm gen:api` to sync `src/api/schema.d.ts` (type aliases in `src/api/types.ts` auto-inherit new schema fields).
- **`src/features/message/templates/index.tsx`**:
  - Show `signName` and `providerTemplateId` inputs in `TemplateFormDialog` when `channelType === 'sms'` (and show SMS signature / provider template ID in the list table).
  - For non-platform tenants (`!isPlatform`), display scope badges (`平台默认` / `已覆盖` / `租户自建`), replace Edit/Delete with one-click「自定义覆盖」(pre-filled create dialog with locked `code`/`locale`/`channelType`) on inherited platform rows, and explain fallback recovery in delete confirmation for overridden rows.
- **`src/features/message/channels/index.tsx`**:
  - For non-platform tenants, display `平台兜底` badge and "由平台托管" target text on `inherited` rows with Edit/Delete hidden; allow deleting own default channels to revert to platform fallback.
- **i18n (`src/i18n/locales/{zh-CN,en-US}.ts`)**:
  - Add complete bilingual labels for SMS cloud fields, scope badges, override action, and fallback hints.
