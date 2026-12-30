# Proposal: Notify Templates & Channels Tenant Scoping + Cloud SMS Fields

- **Tier**: L
- **Status**: Archived
- **Created**: 2026-12-30
- **Target Living Spec**: `docs/specs/notify.md` (plus `docs/specs/core-rbac.md`)

## 1. Background & Problem

Currently, `sys_notify_template` and `sys_notify_channel` are global tables without `tenant_id`, their menus and button permissions (`5300..5303`, `5400..5403`) are marked `platform_only = TRUE`, and all CRUD handlers in `internal/module/notify` enforce `requirePlatform(ctx)`.

In a multi-tenant SaaS deployment, this creates a major functional gap:
1. Each tenant needs its own SMS brand signature, wording, cloud provider audited template IDs (e.g. Aliyun `SMS_xxx`, Tencent template IDs), and custom business notification templates.
2. China SMS providers bind audited signatures and templates to specific cloud accounts/channels, so enterprise tenants also need the ability to configure their own SMTP / SMS channels while smaller tenants seamlessly inherit platform default channels.
3. Because `platform_only = TRUE` blocks permissions from being added to `sys_tenant_package`, platform operators cannot even selectively grant template or channel management via tenant packages.

## 2. Scope

- **In Scope**:
  - Convert `sys_notify_template` and `sys_notify_channel` into tenant-scoped tables (`tenant_id BIGINT NOT NULL DEFAULT 1`) with platform-tenant (`tenant_id = 1`) inheritance/fallback semantics.
  - Add cloud SMS fields `sign_name` and `provider_template_id` to `sys_notify_template`, and forward resolved `signName`, `templateId`, and `templateParams` in SMS drivers (`aliyun` / `tencent` webhook gateway & `console`).
  - Update permissions `5300..5403` to `platform_only = FALSE` and grant them to standard package `package_id = 1` (custom packages remain controllable per package).
  - Return `inherited` / `overridden` metadata on template listing and sanitized `inherited` fallback entries on channel listing (never leaking platform credentials/hosts/endpoints to regular tenants).
  - Update Web UI (`/message/templates` and `/message/channels`) and bilingual `zh-CN` / `en-US` locales to support SMS cloud fields, platform-default badges, one-click tenant override, and revert-to-default deletion.
  - Update unit tests, embedded PostgreSQL multi-tenant integration tests, living specs, and repository docs.
- **Out of Scope**:
  - Tenant scoping for `sys_dict_*` or `sys_storage_config`.
  - Direct cloud SDK dependencies (SMS drivers continue using zero-dependency signed HTTP / REST clients with `netguard` SSRF protection).

## 3. Domain & Access Control Summary

| Dimension | Decision |
| :--- | :--- |
| **Tenancy** | Tenant-scoped (`tenant_id` + `model.TenantScoped`) with platform (`tenant_id = 1`) fallback on read/send |
| **DataScope** | None (tenant-admin / permission-scoped notification settings) |
| **Feature Gate** | `x-feature: notify` |
| **Permission Prefix** | `message:template:{list,create,update,delete}`, `message:channel:{list,create,update,delete}`, `message:sendLog:{list,send}` |
| **Permission ID Block** | Base `5300..5501` (existing IDs updated; no new IDs allocated) |
| **Standard Package Grant** | `5300..5403` updated to `platform_only = FALSE` and granted to `package_id = 1` |

## 4. Risks & Compatibility

- **Dual-DB Compatibility (PG 15+ / MySQL 8.0+)**: Migration `000025_tenant_notify` uses dialect-specific `DROP INDEX` syntax (`DROP INDEX IF EXISTS ...` on PG vs `DROP INDEX ... ON tbl` on MySQL) and deterministic `ALTER TABLE ADD/DROP COLUMN`.
- **Single-Tenant Compatibility**: When `tenant.enabled = false`, all traffic executes under default tenant `1` (`isPlatform = true`), preserving zero-branch behavior.
- **Security**: Platform fallback channels shown to regular tenants must strip `host`, `port`, `username`, `from`, `accountSid`, `endpoint`, `signName`, and `hasSecret` so platform infrastructure is never disclosed; tenant updates/deletes operate strictly within `tenant_id = currentTenantID` so platform/other-tenant IDs return `40400`.
- **Migration Rollback**: `.down.sql` removes non-platform (`tenant_id <> 1`) notify rows before restoring original global unique indexes, and cleanly reverts `sys_permission.platform_only`, `sys_tenant_package_permission`, and `sys_role_permission`.
