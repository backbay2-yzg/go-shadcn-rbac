# 6.2 自动化测试与质量门禁指南

> **一句话看懂**：传统项目靠“人工点点点”测功能，改完 A 模块经常悄悄把 B 模块搞坏。本基座建了一座 **5 层自动化质量金字塔**——从 1 秒静态预检、契约一致性硬校验，到拉起真实 PostgreSQL/MySQL 跑全链路端到端集成测试，再到无头浏览器测 React 页面，每次改完跑一遍心里百分百踏实！

---

## 1. 5 层自动化测试金字塔

```mermaid
flowchart TB
    L5["第 5 层：前端无头浏览器测试<br/>web: pnpm test (Vitest Browser + Chromium)"]
    L4["第 4 层：真实双库端到端集成测试<br/>backends/go: RBAC_TEST_EMBEDDED_PG=1 / MySQL 8"]
    L3["第 3 层：Codegen 生成引擎 & Go 编译校验<br/>RBAC_CODEGEN_GO_TEST=1 node --test tools/codegen/*.test.mjs"]
    L2["第 2 层：后端单测 + 6维契约校验 + 迁移成对测试<br/>go vet + go test -race ./internal/..."]
    L1["第 1 层：仓库 1 秒静态预检 & 前端构建 Lint<br/>preflight.mjs --strict · pnpm build · lint · format:check"]

    L5 --> L4 --> L3 --> L2 --> L1
```

---

## 2. 五大验收命令全量速查

### ① 仓库静态预检（每次提交必跑，耗时 < 1 秒）
```bash
node .agents/skills/rbac-verify/scripts/preflight.mjs --strict
```
**自动检查 5 件大事**：PG/MySQL 迁移成对性、下一个迁移号、`sys_permission` ID 号段冲突与双库一致、`openapi.yaml` 与 `web/src/api/schema.d.ts` 是否漂移、未归档 `docs/changes/` 以及 Go 代码中误用 `.Table(` 风险。

### ② Go 静态检查、竞态检测与单元测试
```bash
cd backends/go
go vet ./...
go test -race -count=1 ./internal/...
go test -count=1 ./...
```
::: warning 警惕默认 `go test ./...` 的“静默跳过”！
在不设置 `RBAC_TEST_EMBEDDED_PG=1` 或 `RBAC_TEST_DRIVER/DSN` 时，`test/integration/` 下的端到端集成测试会打印 **SKIP**！涉及 SQL 迁移、认证或权限修改时，**必须**按下面命令显式开启集成测试！
:::

### ③ Go 真实数据库端到端集成测试（内嵌 PG 或 MySQL）

::: code-group
```powershell [Windows PowerShell（内嵌 PostgreSQL，零安装）]
cd backends/go
$env:RBAC_TEST_EMBEDDED_PG = "1"
# 若首次下载 PG 包较慢，可取消下一行注释使用阿里云镜像：
# $env:RBAC_TEST_PG_REPO = "https://maven.aliyun.com/repository/public"
go test -v -count=1 ./test/integration/
Remove-Item Env:RBAC_TEST_EMBEDDED_PG -ErrorAction SilentlyContinue
```

```bash [macOS / Linux（内嵌 PostgreSQL，零安装）]
cd backends/go
RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/
```

```bash [使用自有 MySQL 8.0 空库运行同一套端到端测试]
cd backends/go
RBAC_TEST_DRIVER=mysql \
RBAC_TEST_DSN="root:pwd@tcp(127.0.0.1:3306)/rbac_test?charset=utf8mb4&parseTime=true&loc=UTC" \
  go test -v -count=1 ./test/integration/
```
:::

### ④ Codegen 全栈代码生成引擎测试
::: code-group
```powershell [Windows PowerShell（仓库根目录）]
$env:RBAC_CODEGEN_GO_TEST = "1"
node --test tools/codegen/engine.test.mjs tools/codegen/dev-middleware.test.mjs
Remove-Item Env:RBAC_CODEGEN_GO_TEST -ErrorAction SilentlyContinue
```

```bash [macOS / Linux（仓库根目录）]
RBAC_CODEGEN_GO_TEST=1 node --test tools/codegen/engine.test.mjs tools/codegen/dev-middleware.test.mjs
```
:::

### ⑤ React 19 前端全检与浏览器测试
```bash
cd web
pnpm gen:api              # 1. 从契约重新生成 TypeScript 类型
pnpm build                # 2. 生成路由树 + TS 严格类型检查 + Vite 打包
pnpm lint                 # 3. ESLint 规范检查
pnpm format:check         # 4. Prettier 代码格式校验（修复跑 pnpm format）
pnpm test:browser:install # 5. 首次运行前安装无头 Chromium（只需装一次）
pnpm test                 # 6. 运行 Vitest 真实浏览器单元测试
```

---

## 3. GitHub Actions CI 流水线（`.github/workflows/ci.yml`）

每次 Push 或提 PR 到 GitHub，仓库自带的 CI 会自动并行跑两套环境：
1. **`go-test` 矩阵任务**：同时拉起官方 `postgres:16-alpine` 和 `mysql:8.0` 容器，跑完 `go vet` 与 `go test -race -v ./...` 全量端到端集成测试；
2. **`web-build` 任务**：跑完 `preflight.mjs --strict`、Codegen 测试、前端契约新鲜度 `git diff` 校验、`build`、`lint`、`format:check` 与 Chromium 无头浏览器测试！

---

跑测试或日常启动遇到红字报错不要慌，下一篇汇总了新手最容易撞上的 20+ 经典问题和 1 分钟速解方案：[6.3 新手高频报错与 1 分钟排错 FAQ](/operations/03-faq)。
