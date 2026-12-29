@AGENTS.md

## Claude Code / 跨工具按需读取指引

本仓库采用分层 `AGENTS.md` 与 `.agents/skills/` 开放标准组织研发规范，请按需读取（避免一次性加载无关上下文）：

1. **目录专项规则（修改对应目录前必读）**：
   - Go 后端与 GORM/租户/数据权限：`backends/go/AGENTS.md`
   - 前端类型生成、Pro 组件与路由守卫：`web/AGENTS.md`
   - PostgreSQL/MySQL 双迁移与权限种子：`db/AGENTS.md`
2. **项目专属工作流 Skills（按任务类型按需读取）**：
   - 迭代分级与 `docs/changes/` 留痕：`.agents/skills/rbac-iterate/SKILL.md`
   - 新增全栈业务模块 6 步 SOP：`.agents/skills/rbac-new-module/SKILL.md`
   - 契约与双库迁移演进：`.agents/skills/rbac-contract-migration/SKILL.md`
   - 前端业务页面与 Pro 组件开发：`.agents/skills/rbac-frontend-page/SKILL.md`
   - 静态预检与分层验收：`.agents/skills/rbac-verify/SKILL.md`
   - 基座克隆派生与多语言后端接入：`.agents/skills/rbac-derive-project/SKILL.md`
3. **现行规格与活跃变更**：
   - 基座现行活规格：`docs/specs/core-rbac.md`
   - 当前进行中的 M/L 级迭代任务：`docs/changes/`
