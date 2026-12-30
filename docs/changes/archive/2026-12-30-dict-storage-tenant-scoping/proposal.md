# Proposal: Tenant Scoping for Dictionary Management & Storage Configuration (BYOS + S3 Key Prefix)

- **Tier**: L
- **Status**: Archived
- **Created**: 2026-12-30
- **Target Living Spec**: `docs/specs/dict.md`, `docs/specs/file-storage.md`, `docs/specs/core-rbac.md`

## 1. Background & Problem

1. **Dictionary Management (`sys_dict_type` / `sys_dict_data`)**: Currently global tables with `platform_only = TRUE` (`1500..1503`). Multi-tenant SaaS tenants cannot define their own business enumerations or customize platform business dictionaries without modifying global rows. Meanwhile, core system enumerations (`sys_common_status`, `sys_user_gender`, `sys_data_scope`, `sys_login_status`) must remain protected from accidental mutation by tenants.
2. **Storage Configuration (`sys_storage_config`)**: Currently a global table with `platform_only = TRUE` (`4200..4203`). Enterprise tenants with Bring-Your-Own-Storage (BYOS) compliance requirements cannot configure their own S3-compatible buckets (OSS/COS/OBS/MinIO/R2/AWS S3) or bucket directory prefixes (`keyPrefix`), while standard tenants should keep using shared platform storage cleanly without seeing infrastructure menus by default.

## 2. Scope

- **In Scope**:
  - Convert `sys_dict_type` and `sys_dict_data` to tenant-scoped tables (`tenant_id BIGINT NOT NULL DEFAULT 1`), adding `builtin` and `overridable` flags on `sys_dict_type`.
  - Add atomic whole-dictionary override endpoint `POST /api/v1/system/dict-types/{id}/override` to clone an overridable platform dictionary type and all its enabled items into the current tenant in one transaction (preventing empty-option gaps).
  - Open permissions `1500..1503` (`platform_only = FALSE`) and grant them to standard tenant package `package_id = 1`.
  - Convert `sys_storage_config` to a tenant-scoped table (`tenant_id BIGINT NOT NULL DEFAULT 1`), add optional S3 `keyPrefix` support (baked into `sys_file.object_key` at upload time so historical files never break if `keyPrefix` changes), forbid `driver = "local"` for non-platform tenants, resolve `driverByID` via dual-source lookup (`currentTenant -> platformTenant`), allow non-platform tenants to clear `isDefault` or delete unused default configs to revert to platform fallback, and expose sanitized read-only `inherited` platform fallback entries.
  - Open permissions `4200..4203` (`platform_only = FALSE`) **without** granting them to standard package `package_id = 1` (enterprise opt-in per package).
  - Update Web UI (`/system/dicts`, `/files/storage`, `useDict` tenant-aware query key) and bilingual `zh-CN` / `en-US` locales.
  - Add comprehensive unit & embedded PostgreSQL integration tests and update living specs.
- **Out of Scope**:
  - Offline cross-bucket historical file migration jobs.
  - Item-level dict merging / tombstones (whole-dictionary atomic override is intentionally chosen for clean deletion and ordering semantics).

## 3. Domain & Access Control Summary

| Dimension | Dict Management | Storage Configuration |
| :--- | :--- | :--- |
| **Tenancy** | Tenant-scoped (`tenant_id` + `model.TenantScoped`) + platform (`1`) fallback | Tenant-scoped (`tenant_id` + `model.TenantScoped`) + platform (`1`) fallback |
| **DataScope** | None | None (files themselves retain `DataScope`) |
| **Feature Gate** | None (core module) | None (core module) |
| **Permission IDs** | `1500..1503` (`platform_only = FALSE`) | `4200..4203` (`platform_only = FALSE`) |
| **Standard Package `1` Grant** | **Yes** (granted in `000026`) | **No** (granted selectively to enterprise packages by platform admins) |

## 4. Risks & Compatibility

- **Dual-DB Compatibility**: `000026_tenant_dict_and_storage` provides paired PG 15+ and MySQL 8.0+ `.up.sql` / `.down.sql` with dialect-correct `BOOLEAN`/`TINYINT(1)` and `DROP INDEX` syntax.
- **Security**:
  - Non-platform tenants are strictly blocked from configuring `driver = "local"`, mutating `builtin` / non-`overridable` dicts, viewing platform storage endpoints/credentials, or resolving another tenant's `storage_id`.
  - `keyPrefix` strictly rejects path traversal (`..`), backslashes, and control characters.
- **Single-Tenant Compatibility**: When `tenant.enabled = false`, all users operate in platform tenant `1` (`isPlatform = true`), preserving zero-branch degradation.
