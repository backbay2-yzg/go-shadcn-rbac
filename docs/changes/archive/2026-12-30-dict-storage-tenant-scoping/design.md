# Technical Design: Tenant Scoping for Dict Management & Storage Configuration

## 1. API Contract (`contracts/openapi.yaml`)

### New Endpoint
| Method & Path | `operationId` | `x-permission` | `x-feature` | `x-audit` | Summary |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `POST /system/dict-types/{id}/override` | `overrideDictType` | `system:dict:create` | — | default (`true`) | 租户原子克隆覆盖平台可覆盖字典类型及全部启用字典项 |

### Updated Schemas
- **`DictType`**: adds required `builtin: boolean`, `overridable: boolean`, `inherited: boolean`, `overridden: boolean`.
- **`DictTypeSave`**: adds optional `overridable: boolean` (effective for platform tenant only).
- **`DictData`**: adds required `inherited: boolean`.
- **`StorageConfig`**: adds required `keyPrefix: string`, `inherited: boolean`.
- **`StorageConfigSave`**: adds optional `keyPrefix: string` (`maxLength: 128`).

## 2. Database & Seed Design (`db/migrations/{postgres,mysql}/000026_tenant_dict_and_storage`)

- **`sys_dict_type`**:
  - Add `tenant_id BIGINT NOT NULL DEFAULT 1`, `builtin BOOLEAN/TINYINT(1) NOT NULL DEFAULT FALSE/0`, `overridable BOOLEAN/TINYINT(1) NOT NULL DEFAULT FALSE/0`.
  - Mark seeded IDs `1..4` as `builtin = TRUE, overridable = FALSE`.
  - Unique index `uk_dict_type_code (tenant_id, code, deleted_at)`, secondary index `idx_dict_type_tenant (tenant_id, status)`.
- **`sys_dict_data`**:
  - Add `tenant_id BIGINT NOT NULL DEFAULT 1`.
  - Unique index `uk_dict_data_value (tenant_id, type_code, value, deleted_at)`, secondary index `idx_dict_data_tenant_type (tenant_id, type_code, sort)`.
- **`sys_storage_config`**:
  - Add `tenant_id BIGINT NOT NULL DEFAULT 1`.
  - Unique index `uk_storage_config_name (tenant_id, name, deleted_at)`, secondary index `idx_storage_config_tenant (tenant_id, is_default, status)`.
- **Permissions**:
  - `UPDATE sys_permission SET platform_only = FALSE WHERE id BETWEEN 1500 AND 1503;` + idempotent insert into `sys_tenant_package_permission` for `package_id = 1`.
  - `UPDATE sys_permission SET platform_only = FALSE WHERE id BETWEEN 4200 AND 4203;` (intentionally **not** inserted into `package_id = 1`).
- **`.down.sql`**: cleans `sys_role_permission` & `sys_tenant_package_permission` for `1500..1503` and `4200..4203`, restores `platform_only = TRUE`, deletes `tenant_id <> 1` rows from `sys_dict_data`, `sys_dict_type`, `sys_storage_config`, drops added indexes/columns, and restores original global unique indexes.

## 3. Go Backend Design (`backends/go/`)

- **Models (`internal/model/models.go`)**: Move `DictType`, `DictData`, `StorageConfig` to tenant section with `TenantScoped`; add `Builtin`, `Overridable` to `DictType`.
- **Dict Module (`internal/module/dict/dict.go`) & Router (`internal/router/router.go`)**:
  - Remove `requirePlatform`; enforce tenant ownership via `db.From(ctx)`.
  - `ListTypes`: platform returns own types; regular tenant merges own types (`overridden` marked against platform active codes) + non-owned enabled platform types (`inherited: true`), sorted by `code ASC, id ASC`.
  - `CreateType`: regular tenant blocked from directly creating a `code` that already exists on platform (non-overridable -> biz error; overridable -> direct to `OverrideType`).
  - `OverrideType`: atomic transaction cloning platform's overridable `DictType` + all its enabled `DictData` into current tenant.
  - `UpdateType` / `DeleteType`: protect `builtin` dicts on platform; block changing `code` on overridden tenant dicts or colliding with platform codes; deleting an overridden tenant dict automatically restores platform inheritance.
  - `ListData`: regular tenant sees own `DictData` (`inherited: false`) if tenant owns `typeCode`, else platform's enabled `DictData` (`inherited: true`).
  - `Options(typeCode)`: if tenant owns `typeCode` -> return tenant enabled items (empty if tenant disabled it); else fallback to platform enabled type + enabled items.
- **Storage Package (`internal/pkg/storage/`)**:
  - Add `KeyPrefix string` to `storage.Config` and `NormalizeKeyPrefix(string) (string, error)` (trim slashes, max 128 chars, clean `[a-zA-Z0-9._-]+` path segments, reject `..`/control/backslash).
- **File Module (`internal/module/file/{dto,service}.go`)**:
  - Remove `isPlatform` gate on storage CRUD; reject non-`s3` driver when `!isPlatform`.
  - Validate & store normalized `keyPrefix` inside encrypted `config_json`; bake `keyPrefix` into `sys_file.object_key` at upload time (`<keyPrefix>/t/<tid>/<yyyy>/<mm>/<id>.<ext>`).
  - `ListStorages`: regular tenant gets own configs + sanitized `inherited: true` platform default fallback (with all paths/endpoints/buckets/keys stripped) whenever tenant has no enabled `is_default = true` config.
  - `defaultDriver`: regular tenant checks own `is_default = true AND status = 1`, else falls back to platform default.
  - `driverByID`: checks current tenant first, else falls back to platform tenant `1` ONLY (protects historical files uploaded before BYOS while preventing cross-tenant access).
  - `UpdateStorage` / `DeleteStorage`: regular tenant may unset `isDefault` (revert new uploads to platform while retaining old config for historical downloads) and delete own default config when unreferenced by tenant's `sys_file`.

## 4. Frontend Design (`web/`)

- Run `pnpm gen:api`; add `overrideDictType` to `web/src/api/index.ts`.
- **`web/src/hooks/use-dict.ts`**: include `tenantId` from `useAuthStore` in React Query `queryKey` (`['dict', tenantId, typeCode]`).
- **`web/src/features/system/dicts/{index,dict-form-dialogs}.tsx`**:
  - Platform UI: add `overridable` switch on `DictTypeFormDialog` (hidden/disabled for `builtin` dicts), show `builtin` / `overridable` badges, protect `builtin` dicts from delete & code change.
  - Tenant UI: show scope badges (`平台内置` / `平台默认` / `已覆盖` / `租户自建`); show one-click「自定义覆盖」button on overridable inherited dicts; hide item create/edit/delete on inherited dicts; lock `code` when editing an overridden dict; explain revert-to-default on delete.
- **`web/src/features/files/storage/{index,storage-form-dialog}.tsx`**:
  - Add `keyPrefix` input for S3 configs and display `bucket / keyPrefix` in Target column.
  - Regular tenant UI: hide `local` driver option (default & lock to `s3`), show `平台兜底` badge and "由平台托管" for `inherited` rows with Edit/Delete hidden, allow deleting own default storage (when unreferenced) to revert to platform fallback.
- **i18n**: add complete `zh-CN` / `en-US` translations for both modules.
