# Technical Design: 1.1 参数配置 + 租户覆盖

## 1. API Contract (`contracts/openapi.yaml`)

| Method & Path | `operationId` | `x-permission` | Summary |
| :--- | :--- | :--- | :--- |
| `GET /public/config` | `getPublicConfig` | *(public)* | 增加可选 `host`/`code` 参数与 `params: Record<string,string>` 白名单公开参数 |
| `GET /system/configs` | `listConfigs` | `system:config:list` | 分页列表（平台返回全部，租户返回 `overridable=true` 项并附带覆盖状态） |
| `POST /system/configs` | `createConfig` | `system:config:create` | 新增全局参数定义（仅平台租户） |
| `PUT /system/configs/{id}` | `updateConfig` | `system:config:update` | 修改全局参数定义与默认值（仅平台租户） |
| `DELETE /system/configs/{id}` | `deleteConfig` | `system:config:delete` | 删除非内置全局参数定义及全部租户覆盖（仅平台租户） |
| `PUT /system/configs/{id}/override` | `setTenantConfigOverride` | `system:config:update` | 设置当前租户对可覆盖参数的覆盖值 |
| `DELETE /system/configs/{id}/override` | `resetTenantConfigOverride` | `system:config:update` | 删除当前租户覆盖值，恢复全局默认 |

## 2. Database & Seed Design (`000004_add_sys_config`)

- `sys_config`（全局表，软删除 `deleted_at`）：`id, config_key, name, config_value (TEXT NULL), value_type, group_name, overridable, public_visible, builtin, remark, created_at, updated_at, deleted_at`，`uk_sys_config_key (config_key, deleted_at)`。
- `sys_tenant_config`（租户表，无软删）：`id, tenant_id, config_key, config_value (TEXT NULL), updated_by, created_at, updated_at`，`uk_tenant_config_key (tenant_id, config_key)`。
- 权限 ID：`1700`（菜单 `/system/configs`，图标 `Cog`，`i18n_key='menu.system.configs'`）、`1701`（新增，`platform_only=TRUE`）、`1702`（修改/覆盖，`platform_only=FALSE`）、`1703`（删除，`platform_only=TRUE`）。
- 初始内置参数：`sys.app.name`、`security.captcha.mode`、`security.captcha.afterFailures`、`security.password.minLength`、`security.password.requireComplexity`、`security.password.maxAgeDays`、`security.password.historyCount`、`security.register.enabled`、`audit.log.retentionDays`。

## 3. Go Backend & Frontend

- `internal/service/configsvc`：挂入 `*app.App.Configs`，读取顺序 `租户覆盖（仅 overridable） -> 全局值 -> fallback`，版本号键 `cfgver:global` 与 `cfgver:<tid>`。
- `internal/module/sysconfig`：CRUD 与覆盖管理，严格校验 `value_type`（`string`/`int`/`bool`/`json`），校验内置参数不可删/不可改 key 与类型，非平台租户访问全局写接口返回 `40300`。
- 前端 `web/src/features/system/configs/`：根据 `me.tenant.isPlatform` 在同一菜单下呈现平台全局视图或租户覆盖视图。
