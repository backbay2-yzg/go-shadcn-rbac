# System Configuration (`sys-config`) Specification

- **Status**: Living Baseline
- **Last Updated**: 2026-12-30
- **Code Locations**:
  - Contract: `contracts/openapi.yaml` (tag: `config`, plus `GET /public/config`)
  - Migrations: `db/migrations/{postgres,mysql}/000004_add_sys_config.{up,down}.sql`, `000014_add_security_configs.{up,down}.sql`, `000022_add_tenant_branding.{up,down}.sql`, `000024_add_api_logs.{up,down}.sql`
  - Go Backend: `backends/go/internal/service/configsvc/`, `backends/go/internal/module/sysconfig/`
  - Web Frontend: `web/src/features/system/configs/`, `web/src/routes/_authenticated/system/configs.tsx`

## 1. Domain Overview & Boundaries

运行时动态参数体系采用“全局定义表 + 租户覆盖表”双表设计（D12）。敏感密钥（存储密钥、短信密钥等）严禁写入参数表。读取优先级：`当前租户覆盖值（仅 overridable=true 且非平台租户） -> sys_config 全局默认值 -> 代码 fallback`。

## 2. Data Model & Invariants

| Table | Scope | Soft Delete | Unique Indexes | Key Columns & Notes |
| :--- | :--- | :--- | :--- | :--- |
| `sys_config` | Global | `deleted_at` (ms) | `(config_key, deleted_at)` | `config_value (TEXT NULL)`, `value_type (string\|int\|bool\|json)`, `group_name`, `overridable`, `public_visible`, `builtin` |
| `sys_tenant_config` | Tenant (`tenant_id`) | None | `(tenant_id, config_key)` | `config_value (TEXT NULL)`, `updated_by` |

### 内置系统参数种子（共 15 项）

- `000004` (`id=1..9`)：`sys.app.name`（可覆盖/公开）、`security.captcha.mode`（默认 `off`，可覆盖/公开）、`security.captcha.afterFailures`（默认 `2`，可覆盖）、`security.password.{minLength,requireComplexity,maxAgeDays,historyCount}`（均可覆盖，前两项公开）、`security.register.enabled`（默认 `false`，可覆盖/公开）、`audit.log.retentionDays`（默认 `90`，仅平台）。
- `000014` (`id=10..12`)：`security.ip.blacklist`（仅平台）、`security.ratelimit.rpm`（仅平台）、`security.session.maxConcurrent`（可覆盖）。
- `000022` (`id=13..14`)：`sys.app.logo`、`sys.login.subtitle`（均可覆盖/公开，支持登录前按子域名/租户编码展示租户品牌）。
- `000024` (`id=15`)：`audit.apiLog.enabled`（默认 `false`，可覆盖，开启后记录含 `GET` 在内的全量 API 访问日志至 `sys_api_log`）。

## 3. Permissions & Cache Invalidation

- **Permission ID Range**: `1700..1703`（`/system/configs`，`1700`/`1702` 授权标准套餐 `1`，`1701`/`1703` 为 `platform_only`）。
- **Versioned Cache**: `cfgver:global`（全局增删改调用 `Configs.BumpGlobal(ctx)`）与 `cfgver:<tid>`（租户覆盖/恢复调用 `Configs.BumpTenant(ctx, tid)`），单键缓存 `cfg:<gver>:<tver>:<tid>:<key>`（TTL 10m），公开参数缓存 `cfgpub:<gver>:<tver>:<tid>`（TTL 5m）。
- **Public Config Anti-Enumeration**: `GET /public/config?host=&code=` 仅返回 `public_visible=true` 的键值；租户不存在或停用时静默回退全局默认值。

## 4. Regression Test Coverage

- Unit tests: `backends/go/internal/service/configsvc/configsvc_test.go`
- Embedded PG integration test: `backends/go/test/integration/api_test.go` (`TestSysConfig`)
