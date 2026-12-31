# Proposal: 未提交代码全量审查问题闭环整改

- **Tier**: L
- **Status**: Archived
- **Created**: 2026-12-30
- **Target Living Spec**: `docs/specs/core-rbac.md`（并同步 `docs/specs/{mfa,notice,notify,job,dict,file-storage,social,message,codegen}.md`）

## 1. Background & Problem

当前工作区包含大量未提交增量代码（多租户租户化、MFA、三方登录、通知渠道、站内信/SSE、定时任务、文件存储、Codegen Studio 与前端 Pro 页面等）。经过两轮全面审查与跨层对抗核验，确认存在 50 项功能/安全缺陷、5 大类规范与文档漂移、16 组重复代码及 10 项性能/部署优化项，需要在合入前按「契约优先 → 双库迁移 → Go 核心与业务模块 → Codegen 工具链 → 前端生成与页面修复 → 集成测试与文档归档」闭环整改，避免安全边界绕过、多租户隔离泄漏、跨数据库迁移回滚破坏及前后端交互死锁。

## 2. Scope

- **In Scope**:
  - 仓库工程卫生与部署/CI 修复（清理泄露上传文件、`.gitignore`/`.dockerignore`/`.gitattributes`、Nginx SSE/上传大小限制、Docker Compose 密钥与卷挂载、MySQL override `depends_on: !reset`、CI race/codegen/format/vitest 门禁）。
  - OpenAPI 契约演进（新增 `40304` 错误码、可选 `mfaSetupRequired` 字段、请求体/集合/长度上界、`importUsers` 可选 `deptId`、`IdPath` 参数统一提升至 path-item 层）。
  - PostgreSQL 15+ 与 MySQL 8.0+ 成对迁移就地修正（保持 `000003..000026` 编号不变，补齐索引、`MEDIUMTEXT`、`sys_user_session.impersonated`、`DROP DEFAULT` 与回滚 SQL 安全性修正）。
  - Go 核心基础设施、安全包（SSRF/JWT/加解密/脱敏）、多租户插件 fail-closed、`MFAGuard` (`40304`)、缓存防洪泛与 18 个业务模块安全/逻辑修复、英文 i18n 与公共代码收敛。
  - Codegen 引擎、模板与开发中间件（Host/CSRF/互斥锁/权限号段/字段校验）安全加固。
  - React 前端契约生成、跨标签页锁屏安全、常驻 SSE、强制 MFA 路由门控、敏感字段只读保护、租户到期日时区一致、公共组件/工具抽取、业务页面修复及全量 Prettier LF 统一。
  - 内嵌 PostgreSQL 安全回归集成测试、活规格与目录级 `AGENTS.md`/Skills 同步及 L 级全量验收归档。
- **Out of Scope**:
  - 新增独立业务模块或扩展 `000027+` 新迁移编号（未提交迁移就地修正）。
  - 替换后端语言实现或重构已有 UI 视觉主题体系。

## 3. Domain & Access Control Summary

| Dimension | Decision |
| :--- | :--- |
| **Tenancy** | 强化多租户硬隔离：`tenant_plugin` 对未跳过租户的 `Table()` 调用 fail-closed；`ctxkit.WithTenant` 重置 skip 标记；租户 `sys_notify_*`/`sys_dict_*`/`sys_storage_config` 去除 `tenant_id` 默认值防止漏填落入平台租户。 |
| **DataScope** | 维持 5 级数据权限并集语义；补齐公告附件校验、文件读取、树父节点校验与批量用户操作的 `perm.DataScope` / `perm.GuardTargetUsers` 边界。 |
| **Feature Gate** | 严格遵循 `x-feature`（`tenant`/`notice`/`job`/`message`/`notify`/`social`/`mfa`/`devtools`）与 fail-closed；`job` 到期提醒增加 `message` 开关校验。 |
| **Permission Prefix** | 复用既有基座权限码（无新增权限节点）；强化 `system:user:viewSensitive` 只读脱敏保护与角色授权防自我提权。 |
| **Permission ID Block** | 无新增 `sys_permission` ID；修正 `000025`/`000026` 回滚脚本仅清理 `tenant_id <> 1` 的角色授权，避免误删平台角色权限。 |
| **Standard Package Grant** | 无变更；`VisiblePermissions` 补齐启用态祖先链闭合裁剪并保留套餐叶子权限祖先目录。 |

## 4. Risks & Compatibility

- **Dual-DB Compatibility (PG 15+ / MySQL 8.0+)**:
  - `000005` 索引回滚区分 PG `DROP INDEX IF EXISTS` 与 MySQL `DROP INDEX ... ON sys_user`。
  - `000008`/`000019` 仅 MySQL 将 `content` 升级为 `MEDIUMTEXT NULL`（PG `TEXT` 本身无 64KB 限制）。
  - `000017`/`000021` 移除 PG `DROP COLUMN IF EXISTS` 保持双库确定性语义。
  - `000021` `sys_user_session.impersonated` 区分 `BOOLEAN NOT NULL DEFAULT FALSE` 与 `TINYINT(1) NOT NULL DEFAULT 0`。
  - `000025`/`000026` 统一使用双库兼容的标准语法 `ALTER TABLE ... ALTER COLUMN tenant_id DROP DEFAULT;`。
- **Backward Compatibility / Migration Rollback**:
  - `UserProfile.mfaSetupRequired` 与 `TokenPair.mfaSetupRequired` 为可选字段（不加入 `required:`），向后兼容现有前端单测与非 MFA 后端。
  - `000026.down.sql` 显式加括号约束 `WHERE tenant_id <> 1 AND (permission_id BETWEEN 1500 AND 1503 OR permission_id BETWEEN 4200 AND 4203)` 并在删除非平台存储配置前先清理关联 `sys_file`，保障 `down -> up` 完整回滚重建无残留。
  - 模拟会话通过 `sys_user_session.impersonated` 持久透传至 JWT Claim，`PasswordGuard`/`MFAGuard` 对模拟态豁免且禁止模拟态篡改租户 MFA，防止平台管理员切换视角被锁死。
