# 2.7 代码生成引擎与 CLI 提案

- **Tier**: L
- **Status**: Archived
- **Created**: 2026-12-30
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.2 2.7) & `docs/decisions.md` (D13)

## 目标

基于 1.1 / 1.5 / 1.6 沉淀的基座规范，构建零第三方依赖的 Node 22 代码生成核心引擎与 CLI（`tools/codegen/`），支持单表（`single`）与树表（`tree`）两种模板：从 YAML/JSON 规格无数据库连接生成全栈代码（OpenAPI 契约片段合并、PG/MySQL 成对迁移与权限种子、Go 模型/模块/路由/集成测试骨架、Web Pro 页面与双语文案），提供 `plan()` 干跑差异预览、`apply()` 路径白名单写入、哈希校验撤销与防腐自动化测试。
