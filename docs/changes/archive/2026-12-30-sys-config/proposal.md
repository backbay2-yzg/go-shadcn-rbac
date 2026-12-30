# Proposal: 1.1 参数配置 + 租户覆盖 (`sys-config`)

- **Tier**: L
- **Status**: Archived <!-- Active | Verified | Archived -->
- **Created**: 2026-12-30
- **Target Living Spec**: `docs/specs/sys-config.md`
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.1 1.1) & `docs/decisions.md` (D12)

## 1. Background & Problem

后续验证码、密码策略、上传限制、日志保留天数、注册开关与租户品牌等模块均依赖运行时动态参数配置。按 D12 决策，系统需要定义与覆盖分表（全局表 `sys_config` + 租户表 `sys_tenant_config`），提供类型化读取与版本化缓存，并在阶段一同步交付租户覆盖管理界面。

## 2. Scope

- **In Scope**:
  - OpenAPI 契约新增 `/system/configs*` 6 个接口，扩展 `GET /public/config` 支持可选 `host`/`code` 参数与 `params` 白名单参数映射。
  - 成对 PG/MySQL 迁移 `000004_add_sys_config.{up,down}.sql`：建表 `sys_config`、`sys_tenant_config`，写入菜单与按钮权限种子 `1700..1703`（授权标准套餐 `package_id = 1`），内置初始安全/审计参数种子。
  - Go 独立核心服务 `internal/service/configsvc`（类型化读取 `String`/`Int`/`Bool`/`JSON`、租户覆盖回退全局再回退代码默认值、版本化缓存 `cfgver:global` + `cfgver:<tid>`）与管理模块 `internal/module/sysconfig`。
  - 前端 `/system/configs` 页面与弹窗（平台视角管理全局定义，租户视角覆盖/恢复默认），完整 `zh-CN` / `en-US` 双语。
- **Out of Scope**:
  - 敏感密钥（存储密钥、短信密钥）不进入参数表，由各自模块加密存储。

## 3. Domain & Access Control Summary

| Dimension | Decision |
| :--- | :--- |
| **Tenancy** | `sys_config` 全局表 + `sys_tenant_config` 租户表（`model.TenantScoped`） |
| **DataScope** | None（全局/租户级系统配置） |
| **Feature Gate** | None（核心模块） |
| **Permission Prefix** | `system:config:{list,create,update,delete}` |
| **Permission ID Block** | `1700..1703`（基座 `1000` 系统管理段） |
| **Standard Package Grant** | `1700`（列表）与 `1702`（修改/覆盖）授权标准套餐 `package_id = 1`；`1701`/`1703` 标记 `platform_only = TRUE` |
