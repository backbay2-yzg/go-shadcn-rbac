# 字典管理活规格（Dictionary Management Specification）

- **Status**: Living Baseline
- **Last Updated**: 2026-12-30
- **Code Locations**:
  - Contract: `contracts/openapi.yaml` (tag: `dict`)
  - Migrations: `db/migrations/{postgres,mysql}/000001_init_schema.{up,down}.sql`, `000002_seed_data.{up,down}.sql`, `000003_add_i18n.{up,down}.sql`, `000026_tenant_dict_and_storage.{up,down}.sql`
  - Go Backend: `backends/go/internal/module/dict/dict.go`, `backends/go/internal/model/models.go`
  - Web Frontend: `web/src/features/system/dicts/`, `web/src/hooks/use-dict.ts`

## 1. 领域边界与多租户继承模型

字典管理采用 **「两表 `tenant_id` 租户化 + `builtin`/`overridable` 保护 + 整字典原子克隆覆盖 + 平台兜底」** 模型：
- 平台租户 `1` 维护内置系统枚举与平台默认业务字典；内置 4 个系统字典（`sys_common_status`、`sys_user_gender`、`sys_data_scope`、`sys_login_status`）标记 `builtin = TRUE, overridable = FALSE`，禁止删除、禁止改编码、禁止开放租户覆盖。
- 平台可将非内置业务字典设置为 `overridable = TRUE`，允许普通租户通过 `POST /api/v1/system/dict-types/{id}/override` 在单事务内原子克隆整组 `DictType + 全部启用 DictData` 到本租户，避免分步创建导致下拉选项空白窗口。
- 普通租户可自由新建、修改、删除自有业务字典（不同租户编码互不冲突）；已覆盖的平台字典禁止修改 `code`，删除该覆盖字典后自动恢复继承平台默认字典。

## 2. 数据表与唯一约束

| Table | Scope | Soft Delete | Unique Indexes | Key Columns & Notes |
| :--- | :--- | :--- | :--- | :--- |
| `sys_dict_type` | Tenant (`tenant_id`) | `deleted_at` (ms) | `(tenant_id, code, deleted_at)` | `builtin`, `overridable`, `status` (`1`/`2`) |
| `sys_dict_data` | Tenant (`tenant_id`) | `deleted_at` (ms) | `(tenant_id, type_code, value, deleted_at)` | `label`, `i18n_key`, `value`, `tag_type`, `sort`, `status` |

## 3. 权限、解析优先级与缓存

- **权限号段**：`1500..1503`（`/system/dicts`，`system:dict:{list,create,update,delete}`），`platform_only = FALSE`，已默认授权标准套餐 `package_id = 1`。
- **`GET /api/v1/system/dicts/{typeCode}`**（`x-permission: ""` 仅登录）：优先查询当前租户是否存在该 `typeCode`（存在即完全由当前租户接管，停用返回 `[]`）；不存在且非平台租户时回退查询平台租户 `1` 的启用字典与启用项。
- **管理端合并视图**：
  - `GET /system/dict-types`：普通租户合并本租户字典（标注 `overridden` / `租户自建`）与未被占用的平台启用字典（`inherited = true`），按 `code ASC` 排序分页。
  - `GET /system/dict-data`：若当前租户拥有该 `typeCode` 返回本租户字典项（`inherited = false`）；否则返回平台启用字典项（`inherited = true`，只读）。
- **前端缓存**：`useDict(typeCode)` 的 React Query 键包含 `tenantId`（`['dict', tenantId, typeCode]`），避免切换租户模拟或账号切换产生跨租户缓存串读。

## 4. 回归测试覆盖

- 集成测试：`backends/go/test/integration/dict_storage_tenant_test.go`（`TestDictMultiTenantScoping`）
