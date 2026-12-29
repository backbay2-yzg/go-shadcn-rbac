# `docs/changes/` — 迭代变更留痕与跨会话协作目录

本目录存放 **M 级（中迭代）** 与 **L 级（大迭代）** 的设计、实施计划与任务进度清单，使多步迭代可追踪、可审计、可跨会话无缝续做。

> **注意**：所有迭代计划与提案文档一律存放在本目录下（`docs/changes/YYYY-MM-DD-<slug>/`），严禁写入 `docs/superpowers/` 等外部插件默认目录。

## 1. 分级建档规则

| 级别 | 判定标准 | 目录与文件要求 |
| :--- | :--- | :--- |
| **S 级（快车道）** | 单层小修、样式/文案调整、单点 Bug 修复（不涉及表结构或契约变更） | **不在本目录创建文件**，直接修改并运行改动端校验 |
| **M 级（中迭代）** | 已有模块扩字段、增改少量接口、单表增量迁移、局部业务规则调整 | 创建 `YYYY-MM-DD-<kebab-slug>/plan.md` |
| **L 级（大迭代）** | 新增全栈业务模块、跨模块重构、基座架构演进、接入新语言后端 | 创建 `YYYY-MM-DD-<kebab-slug>/` 三件套：`proposal.md` + `design.md` + `tasks.md` |

标准模板见 `.agents/skills/rbac-iterate/references/templates.md`。

## 2. 文档职责（L 级三件套 & M 级单文件）

- **`plan.md`（M 级）**：合并记录变更目标、受影响契约/表/代码路径清单、带 `- [ ]` 复选框的执行步骤与验收命令结果。
- **`proposal.md`（L 级）**：记录业务背景、核心目标、明确的非目标（Out of Scope）、多租户/数据权限/兼容性影响评估。
- **`design.md`（L 级）**：记录 OpenAPI 路径与错误码设计、PG/MySQL 表结构与 `sys_permission` ID 号段规划、Go 模块与前端页面组件拆分方案。
- **`tasks.md`（L 级）**：按「契约 → 双库迁移与权限种子 → Go 实现 → 前端实现 → 分层验收」排列的细粒度 `- [ ]` / `- [x]` 任务清单。**跨会话续做时，AI 首先读取 `tasks.md` 定位第一个未完成项。**

## 3. 生命周期流转（Active → Verified → Archived）

1. **Active（进行中）**：
   - 目录直接位于 `docs/changes/YYYY-MM-DD-<slug>/`。
   - 新会话启动时，`.agents/hooks.json`（`SessionStart`）与 `preflight.mjs` 会自动扫描本目录（排除 `archive/` 与 `README.md`），提示当前进行中的变更及剩余未勾选任务数。
2. **Verified（已验收）**：
   - 按 `.agents/skills/rbac-verify/SKILL.md` 执行对应级别的验证套件，将实测通过的命令与结论填入文档，勾选全部 `- [x]` 条目。
3. **Archived（已归档）**：
   - 若为 L 级迭代（或涉及基座核心行为变更），先将最新现行事实同步至 [docs/specs/](../specs/README.md) 对应规格文档。
   - 将整个目录移动至 `docs/changes/archive/YYYY-MM-DD-<slug>/`，保持活跃区干净。
