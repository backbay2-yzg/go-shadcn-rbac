---
name: rbac-verify
description: >-
  Runs static preflight checks and tiered S/M/L verification suites for the RBAC
  management system before completing an iteration, archiving changes, or committing.
  Use this skill whenever verifying OpenAPI contract sync, PostgreSQL/MySQL migration
  parity, Go backend unit or embedded-PostgreSQL integration tests, or React frontend
  codegen, build, lint, dead-code, and browser tests.
---

# RBAC 智能分层验收（`rbac-verify`）

任何迭代（S / M / L）在宣称完成、归档 `docs/changes/<slug>/` 或提交代码前，必须按本 Skill 执行**「静态预检 + 按改动面分层的真实命令验证」**。严禁未经执行真实命令而口头宣称“测试通过”。

> 若当前环境已启用 `superpowers` 插件，本 Skill 的分层验证清单即作为其 `verification-before-completion` 纪律在本仓库的具体验收证据标准；未安装插件时独立闭环执行。

---

## Step 1：运行跨平台静态预检脚本

从任意工作目录直接运行零依赖 Node 22 脚本 [preflight.mjs](./scripts/preflight.mjs)（Windows 环境可能未安装 GNU `make`，请优先直接执行 `node`，`make preflight` 仅作可选别名）：

```bash
# 常规可读输出（默认退出码恒为 0，适合迭代前查询迁移号/权限号段或中途自检）
node .agents/skills/rbac-verify/scripts/preflight.mjs

# 机器可读 JSON 输出
node .agents/skills/rbac-verify/scripts/preflight.mjs --json

# 严格门禁模式（收尾验收必跑：存在契约/迁移失配等硬漂移错误时以退出码 1 失败）
node .agents/skills/rbac-verify/scripts/preflight.mjs --strict
```

### `preflight.mjs` 检查项与退出码语义

| 检查项 | 判定逻辑 | 级别（`--strict` 行为） |
| :--- | :--- | :--- |
| **1. 双库迁移对齐** | 比对 `db/migrations/postgres/` 与 `mysql/` 文件集合是否一一对应、强制 6 位及以上数字前缀、每个 `<ver>_<name>` 是否同时具备 `.up.sql` 与 `.down.sql`、有无重复数值版本号，并输出下一个 6 位可用编号（如 `000003`） | 硬错误（`--strict` 退出 `1`） |
| **2. `sys_permission` 号段** | 顺序解析 `db/migrations/{postgres,mysql}/*.up.sql`（兼容 `DELETE` 与 `ON CONFLICT` / `ON DUPLICATE KEY` 幂等更新），校验双库权限 ID 集合一致、检测重复 ID，并推荐下一个 `10000+` 业务百位/千位可用号段（`1000..9999` 为基座保留） | 重复 ID 或双库不一致为硬错误；号段为信息输出 |
| **3. 契约与前端类型同步** | 基于 `git status --porcelain=v1 -z -uall` 检查：当 `contracts/openapi.yaml` 有未提交改动/新增，且 `web/src/api/schema.d.ts` 未重新生成（支持仅修改 `x-permission` 等扩展元数据时通过 `pnpm gen:api` 刷新 `mtime` 解锁）时触发漂移提示；干净工作区不对比时间戳 | 硬错误（`--strict` 退出 `1`） |
| **4. 活跃迭代任务进度** | 扫描 `docs/changes/`（排除 `archive` 与 `README.md`，目录不存在时优雅跳过），汇总未归档变更目录与 `plan.md` / `tasks.md` 中未勾选 `- [ ]` 数量 | 提醒（`warn`，`--strict` 仍退出 `0`） |
| **5. Go `.Table(` 租户安全扫描** | 跨行扫描 `backends/go/internal/**/*.go`（排除 `*_test.go`）中非注释、非字符串的 `.Table(` 调用（含多行链式调用）——GORM `tenant_plugin.go` 仅对 `Model(&X{})`/结构体识别租户表，对无 `Schema` 的 `.Table(...)` 在未显式 `ctxkit.SkipTenant(ctx)` 时会失败关闭并返回 `db.ErrTenantMissing` | 提醒（`warn`，须改用 `.Model(&model.X{})`） |

---

## Step 2：按变更路径与任务级别（S / M / L）选择必跑套件

先查看 `git status` / `git diff --name-only` 确认本次改动触及的目录，再按**「路径触发规则 ∪ S/M/L 级别基线」**取并集执行：

### A. 变更路径触发矩阵

| 触及路径 | 必跑验证动作 | 验证重点 |
| :--- | :--- | :--- |
| `contracts/openapi.yaml` | 1. `cd web && pnpm gen:api`<br>2. `cd backends/go && go test -count=1 ./internal/router/...`<br>3. `cd web && pnpm build && pnpm lint` | OpenAPI 3.1 语法合法、`schema.d.ts` 最新、`TestRoutesMatchContract` 校验路由 Method/Path/`OperationID`/`Perm`/`Public`/`Feature`/`NoAudit` 完全一致 |
| `db/migrations/**` | 1. `cd backends/go && go test -count=1 ./internal/infra/db/...`<br>2. **内嵌 PostgreSQL 集成测试**（见 Step 3 双 Shell 命令） | `TestMigrationsParity` 通过；`resetDB` 真实跑通全部 `.down.sql` 回滚 + `.up.sql` 重建与种子写入 + 全链路 API 回归 |
| `backends/go/**` | 1. `cd backends/go && go vet ./... && go test -count=1 ./...`<br>2. 若触及认证/会话、权限计算/`DataScope`、多租户回调、中间件或新增模块：**追加内嵌 PG 集成测试** | 编译静态检查、路由契约测试、单元测试与端到端 HTTP + DB 行为无回归 |
| `web/**` | 1. `cd web && pnpm build && pnpm lint`<br>2. 若修改工具函数/Hooks/组件测试或含 `*.test.{ts,tsx}`：`cd web && pnpm test`<br>3. M/L 级新增模块或重构清理：参考运行 `cd web && pnpm knip`（仅核查本次新增文件是否遗留死代码；基座预留组件与 `schema.d.ts` 默认会使 `knip` 退出码非 `0`，不作为硬阻断门禁） | `tsr generate` 路由树生成、`tsc -b` 严格类型校验、Vite 打包、ESLint（含 `consistent-type-imports` / `no-console`）、Vitest 浏览器单测与新增死代码巡检 |

### B. S / M / L 级别最低验收基线

- **S 级（快车道：单端小修、样式/文案微调、局部 Bug 修复，无契约与迁移改动）**：
  - `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`
  - 改动端快速校验（Go 端 `go vet ./... && go test -count=1 ./...`；或 Web 端 `pnpm build && pnpm lint`）。
- **M 级（中迭代：已有模块增改字段/接口、业务规则调整、单表增量迁移）**：
  - `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`
  - 触及契约时双端同步校验（Go `vet` + `go test -count=1 ./...` + Web `pnpm gen:api && pnpm build && pnpm lint`）。
  - **自动升级规则**：只要包含 `db/migrations/` 变更或认证/权限/租户逻辑变更，**必须追加内嵌 PG 集成测试**。
  - 确认 `docs/changes/YYYY-MM-DD-<slug>/plan.md` 任务全部勾选 `- [x]` 后再归档至 `docs/changes/archive/`（详见 [rbac-iterate](../rbac-iterate/SKILL.md)）。
- **L 级（大迭代：新增全栈业务模块、跨模块重构、基座架构演进）**：
  - `node .agents/skills/rbac-verify/scripts/preflight.mjs --strict`
  - Go 全套：`go vet ./...` + `go test -count=1 ./...` + **内嵌 PG 集成测试**。
  - Web 全套：`pnpm gen:api` + `pnpm build` + `pnpm lint` + 相关 `pnpm test`（外加 `pnpm knip` 辅助巡检本次新增导出）。
  - 确认 `docs/changes/YYYY-MM-DD-<slug>/tasks.md` 全部勾选 `- [x]` 并已同步更新 `docs/specs/<domain>.md` 后再归档。

---

## Step 3：跨平台命令速查与环境避坑指南

> [!IMPORTANT]
> Windows PowerShell（`pwsh`）**不支持** `VAR=1 command` 的 POSIX 行内环境变量语法。请根据当前终端 Shell 复制对应命令，并在同一会话结束后清理临时环境变量。

### 1. Go 静态检查与单元测试（契约 + 迁移成对 + 业务单测）

```powershell
# PowerShell (pwsh) / POSIX Bash 通用
cd backends/go
go vet ./...
go test -count=1 ./...
```

### 2. Go 内嵌 PostgreSQL 端到端集成测试

#### Windows PowerShell (`pwsh`)

```powershell
cd backends/go
$env:RBAC_TEST_EMBEDDED_PG="1"; go test -v -count=1 ./test/integration/; Remove-Item Env:RBAC_TEST_EMBEDDED_PG -ErrorAction SilentlyContinue
```

#### POSIX Bash（macOS / Linux / CI）

```bash
cd backends/go
RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/
```

#### 首次运行下载嵌入式 PG 超时的镜像回退（`RBAC_TEST_PG_REPO`）

`test/integration/setup_test.go` 在端口 `54329` 启动内嵌 PostgreSQL，首次运行默认从 Maven Central 下载二进制（注意：与 `cmd/devpg` 默认阿里云镜像的 `RBAC_PG_REPO` 不同，集成测试读取的是 `RBAC_TEST_PG_REPO`）。若网络拉取超时，指定阿里云镜像重试：

```powershell
# Windows PowerShell (pwsh)
cd backends/go
$env:RBAC_TEST_EMBEDDED_PG="1"; $env:RBAC_TEST_PG_REPO="https://maven.aliyun.com/repository/public"; go test -v -count=1 ./test/integration/; Remove-Item Env:RBAC_TEST_EMBEDDED_PG, Env:RBAC_TEST_PG_REPO -ErrorAction SilentlyContinue
```

```bash
# POSIX Bash
cd backends/go
RBAC_TEST_EMBEDDED_PG=1 RBAC_TEST_PG_REPO=https://maven.aliyun.com/repository/public go test -v -count=1 ./test/integration/
```

> 如需针对真实 MySQL 8.0 验证方言迁移与查询，可准备**专用空测试库**（测试会执行 `Down()` 清库重建）并设置 `RBAC_TEST_DRIVER=mysql` 与 `RBAC_TEST_DSN="user:pwd@tcp(127.0.0.1:3306)/rbac_test?charset=utf8mb4&parseTime=true&loc=UTC"` 运行 `./test/integration/`。

### 3. 前端类型生成、构建、Lint、死代码与浏览器测试

```powershell
# PowerShell (pwsh) / POSIX Bash 通用
cd web
pnpm gen:api          # 从 ../contracts/openapi.yaml 生成 src/api/schema.d.ts
pnpm build            # 依次执行 tsr generate && tsc -b && vite build
pnpm lint             # ESLint 检查
pnpm knip             # 辅助巡检本次新增未引用导出（基座预留原语与 schema.d.ts 会报非 0，切勿删除基座预留代码或手改 schema.d.ts）
pnpm test             # Vitest Browser Mode（Playwright 无头 Chromium）
```

> **Vitest 浏览器依赖提示**：`pnpm test` 使用 `@vitest/browser-playwright`（无头 Chromium）。若本机首次运行提示缺少 Playwright Chromium 浏览器二进制，先执行一次 `cd web && pnpm test:browser:install` 再重跑 `pnpm test`。

---

## Step 4：输出可核查的验收报告

全部必跑项通过后，在回复或归档说明中按以下结构输出精炼验收摘要：

1. **迭代级别与影响面**：`S / M / L` + 变更模块/目录清单。
2. **已执行命令与真实结果**：逐条列出 `preflight.mjs --strict`、Go 测试、Web 构建/Lint/测试的实际通过状态（失败过的项需确认修复后重跑全绿）。
3. **未执行项与遗留风险说明**：如未触发内嵌 PG 集成测试或未跑 `pnpm test` 的明确原因，以及是否需要人工在浏览器核对交互视觉。
