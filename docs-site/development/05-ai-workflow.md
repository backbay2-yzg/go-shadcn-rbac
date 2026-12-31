# 5.5 用 AI Skills 协作开发与派生新项目

> **一句话看懂**：本仓库天生为 **AI 原生协作（AI-Native Engineering）** 设计——通过 **分层的 `AGENTS.md` 宪法 + 6 个按需加载的专属 Skills + 迭代留痕机制（`docs/changes/`）+ `preflight.mjs` 自动化预检**，让 AI 写出的每一行代码都严格遵守契约、双库等价、多租户隔离与测试规范，不再“写着写着把架构写烂”！

---

## 1. 分层规则与 6 大专属 Skills 路由图

```mermaid
flowchart TB
    ROOT["根目录 AGENTS.md<br/>全局 7 条架构铁律 + S/M/L 迭代分级"]
    ROOT -->|"改 db/ 前必读"| DB_R["db/AGENTS.md<br/>双库迁移与权限种子规范"]
    ROOT -->|"改 backends/go/ 前必读"| GO_R["backends/go/AGENTS.md<br/>Go 分层/DataScope/缓存失效规范"]
    ROOT -->|"改 web/ 前必读"| WEB_R["web/AGENTS.md<br/>Pro 组件/Hooks/路由守卫/双语规范"]

    subgraph SKILLS[".agents/skills/ — 6 个项目专属 Skills"]
        K1["rbac-iterate<br/>多步迭代总控 · S/M/L 分级 · 跨会话恢复"]
        K2["rbac-new-module<br/>从零落地完整全栈新模块"]
        K3["rbac-contract-migration<br/>演进 OpenAPI 与 PG/MySQL 双迁移"]
        K4["rbac-frontend-page<br/>构建 React Pro CRUD 页面与权限"]
        K5["rbac-verify<br/>运行 preflight.mjs 与 S/M/L 分层验收"]
        K6["rbac-derive-project<br/>克隆派生新项目 / 接入其他语言后端"]
    end

    ROOT --> SKILLS
```

---

## 2. S / M / L 三级迭代管理法（小事快做，大事留痕）

不是改个按钮文案也要写三份设计文档！本仓库把所有研发任务科学分成 **3 档**：

| 级别 | 典型场景 | 文档留痕（`docs/changes/`） | 最低验收标准 |
| :---: | :--- | :--- | :--- |
| **S 级** | 单端文案/样式小修、单点 Bug（不改表、不改契约） | 不建变更目录，直接改 | `preflight.mjs --strict` + 改动端构建/单测 |
| **M 级** | 现有模块加字段、增改少量接口、单表增量迁移 | 建 `docs/changes/YYYY-MM-DD-<slug>/plan.md`，完成后移入 `archive/` | `preflight --strict` + 双端构建/Lint +（含迁移或权限变更时）内嵌 PG 集成测试 |
| **L 级** | 新增完整全栈模块、跨模块大重构、基座演进 | 建 `{proposal,design,tasks}.md`，完成后同步更新 `docs/specs/<domain>.md` 并归档 | 全量验收（`preflight --strict` + Go `vet`/单测/内嵌 PG 集成测试 + Web `gen:api`/`build`/`lint`/`vitest`） |

::: tip 跨会话无缝接力
因为所有 M/L 级任务都在 `docs/changes/<日期-任务名>/` 下维护带有勾选框 `- [x]` / `- [ ]` 的清单，即使今天聊满上下文明天换一个全新对话窗口，AI 跑一遍 `preflight.mjs` 就能立刻识别未勾选的剩余任务，从断点精准续写！
:::

---

## 3. 从本基座派生一个全新业务项目（Checklist）

想拿这套基座作为起点，开发你自己的 **ERP / CRM / 医疗系统 / 电商后台**？按下面 5 步快速克隆 rebrand（也可直接触发 `rbac-derive-project` Skill 让 AI 全自动带你完成）：

1. **克隆并重设 Git 仓库**：克隆本仓库，清理/重设远程 `origin` 为你的新业务仓库地址；
2. **全局品牌与标识符替换**：
   - 更新 Go 模块名（`backends/go/go.mod` 与对应 import 路径，默认为 `rbac/server`）；
   - 更新 Redis 缓存前缀（默认为 `rbac:`）、默认数据库名、Docker Compose 卷名与容器名；
   - 更新 `config.yaml` 的 `app.name`、`jwt.issuer`，以及种子参数 `sys.app.name`、`sys.login.subtitle` 与前端 `index.html` 标题/Logo；
3. **按需裁剪可选模块**：在 `config.yaml` 中只打开你需要的 `features.*`（如不需要三方登录或定时任务保持默认关闭即可，零干扰）；
4. **分配你的业务权限号段**：你所有的业务模块从 `sys_permission.id >= 10000` 起步，完全不碰 `1000..9999` 基座段；
5. **验收初始化**：跑一遍 `preflight.mjs --strict`、`go test ./...`、`pnpm build` 确认全绿后打上首个业务基线标签！

---

## 延伸阅读与权威参考

- **Conventional Commits 提交规范**：[Conventional Commits 1.0.0（中文）](https://www.conventionalcommits.org/zh-hans/v1.0.0/)

如果你的团队主力技术栈不是 Go，而是 Java（Spring Boot）、Python（FastAPI）或 Node.js（NestJS），下一篇告诉你如何无缝替换后端：[5.6 接入 Java / Python 等其他语言后端](/development/06-multi-language-backend)。
