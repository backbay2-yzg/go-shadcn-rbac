# Proposal: 0.2 i18n 基础设施（前后端双语与区域适配）

- **Tier**: L
- **Status**: Archived <!-- Active | Verified | Archived -->
- **Created**: 2026-12-30
- **Target Living Spec**: `docs/specs/i18n.md`（同步更新 `docs/specs/core-rbac.md`）
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.0 0.2) & `docs/decisions.md` (D17)

## 1. Background & Problem

本项目明确面向海外及英文场景（D17）。当前前端所有界面文案（约 580 行中文）、菜单标题、字典标签、表单校验、日期格式均为中文硬编码；后端 `errs` 预定义消息、`validate` 校验消息及业务提示均为中文硬编码；用户无法保存语言/时区偏好，且缺乏面向海外用户的国际电话号码校验规则。此外，后续 20+ 个阶段一至阶段四模块都将持续新增页面和接口，因此必须在阶段零一次性把前后端 i18n 基础设施搭建到位，并作为后续所有迭代的强制验收基线。

## 2. Scope

- **In Scope**:
  - **OpenAPI 契约演进**：
    - `PublicConfig` 新增 `defaultLocale`、`supportedLocales`；
    - `MenuItem`、`Permission`、`PermissionSave` 新增 `i18nKey`；
    - `DictData`、`DictDataSave`、`DictOption` 新增 `i18nKey`；
    - `UserProfile`、`UpdateProfileRequest`、`User`、`UserUpdate` 新增 `locale` 与 `timezone`。
  - **成对 PG / MySQL 迁移 `000003_add_i18n.{up,down}.sql`**：
    - 为 `sys_permission`、`sys_dict_data` 增加 `i18n_key` 列并为既有 41 条权限与 12 条字典项种子回填标准键；
    - 为 `sys_user` 增加 `locale` 与 `timezone` 列。
  - **Go 后端 i18n**：
    - 新增 `internal/pkg/i18n` 语言归一化与中英翻译表；
    - 新增 `middleware.Locale()` 解析 `Accept-Language` 写入 `ctxkit.Locale(ctx)` 并回传 `Content-Language`；
    - `validate` 字段校验消息按 `locale` 输出中英文，并新增国际宽松 `phone` 校验标签（不写死中国大陆号段）；
    - `resp.Fail` 按 `locale` 本地化预定义错误、字段错误和业务消息；
    - `auth`、`permission`、`dict`、`user` 模块完整支持 `i18nKey` / `locale` / `timezone`。
  - **Web 前端 i18n（`zh-CN` + `en-US`）**：
    - 引入 `i18next` + `react-i18next`，建设双语语言包；
    - Axios 请求拦截器自动附带 `Accept-Language`；登录后优先同步用户 `me.user.locale`；
    - 新增 `LanguageSwitch` 顶栏与登录页语言切换器，同步 `<html lang>`；
    - `format.ts` 按当前语言区域与用户时区格式化日期/数字；
    - 菜单与字典项优先使用 `i18nKey` 翻译并回退 `title` / `label`；
    - 完整提取现有全部前端页面与 Pro/Layout 组件中文文案至 `zh-CN` / `en-US`；
    - 修复既有 `search-provider.test.tsx` 测试并补充 i18n 单测。
- **Out of Scope**:
  - 阿拉伯语等 RTL 布局切换的深度适配（`DirectionProvider` 已预留，暂仅交付 `zh-CN` 与 `en-US`）；
  - 业务内容多语言存储（如公告正文多语言版本）；
  - 浏览器外置翻译平台（Crowdin/Lokalise）集成。

## 3. Domain & Access Control Summary

| Dimension | Decision |
| :--- | :--- |
| **Tenancy** | 仅增量扩列既有全局表（`sys_permission`、`sys_dict_data`）与租户表（`sys_user`），无新增表 |
| **DataScope** | 复用 `sys_user` 现有 `perm.DataScope` |
| **Feature Gate** | None（核心基础设施，始终启用） |
| **Permission Prefix** | 无新增接口与菜单权限码 |
| **Permission ID Block** | None（仅为既有 `1000..3204` 回填 `i18n_key`） |
| **Standard Package Grant** | 无新增权限 ID |

## 4. Risks & Compatibility

- **Dual-DB Compatibility (PG 15+ / MySQL 8.0+)**: `ALTER TABLE ... ADD COLUMN` 与 `DROP COLUMN` 均不使用 `IF [NOT] EXISTS`（MySQL 8.0 不支持），`UPDATE` 回填语法两库完全一致。
- **Backward Compatibility**: `i18nKey`、`locale`、`timezone` 在写入 DTO 中均可为空字符串（默认兼容旧请求）；前端读取时若 `i18nKey` 为空或翻译键缺失，平滑回退到数据库原始 `title`/`label`。
- **Migration Rollback**: `000003_add_i18n.down.sql` 精确删除 4 个新增列，保证 `resetDB` 回滚/重建 100% 幂等。
