# 代码生成规格（Codegen Engine + CLI + Web Studio）

## 1. 概述
- **范围**：单表 CRUD（`single`）与树表 CRUD（`tree`）全栈模块生成（OpenAPI 契约 + PostgreSQL/MySQL 成对迁移与权限种子 + Go Model/Module/Router/集成测试 + React Pro 页面/表单/路由/双语词典 + Spec YAML 快照）。
- **唯一引擎**：纯 Node 22+ 零外部依赖引擎位于 `tools/codegen/`，同时服务 CLI（2.7）与开发态 Web Studio（2.8）。
- **安全护栏**：
  - 写入路径严格白名单（`contracts/`、`db/migrations/`、`backends/go/internal/`、`backends/go/test/integration/`、`web/src/`、`codegen/`），禁止路径穿越。
  - 哈希校验撤销（`codegen/.history/<runId>.json`）：记录新增文件与修改文件前后 SHA-256 哈希与原始 `mtime`，仅在目标文件未被手工修改时执行撤销。
  - 固定白名单校验流水线（`pnpm gen:api`、`pnpm gen:routes`、`preflight.mjs --strict`、`go vet ./...`、`go test ./internal/infra/db ./internal/router`、`tsc -b`），不接受任意 shell 参数。

## 2. CLI 用法
```bash
node tools/codegen/cli.mjs meta
node tools/codegen/cli.mjs validate codegen/specs/<module>.yaml
node tools/codegen/cli.mjs plan codegen/specs/<module>.yaml
node tools/codegen/cli.mjs apply codegen/specs/<module>.yaml [--force] [--verify]
node tools/codegen/cli.mjs history
node tools/codegen/cli.mjs undo <runId>
```

## 3. 开发态 Web Studio（`/devtools/codegen`）
- **菜单权限**：迁移 `000016` 新增 `6100`（`devtools:codegen:view`，`platform_only=TRUE`，`feature='devtools'`）。
- **Vite 插件**：`web/vite-plugin-codegen.ts` + `tools/codegen/dev-middleware.mjs`。
  - `serve` 模式注入虚拟模块 `virtual:rbac-codegen-token`（随机 32 字节 CSRF Token）并在 `/__rbac/codegen/*` 暴露本地中间件：强制校验 loopback 来源 IP、`Host` 白名单（仅放行 `localhost`/`127.0.0.1`/`[::1]` 防 DNS Rebinding）、`Sec-Fetch-Site`（拒绝 `cross-site`）、`Origin` 以及 `X-RBAC-Codegen-Token`（`GET /runs/:id/events` 另接受每次运行独立生成的 `?streamToken=`，绝不在查询参数中接收主 CSRF Token），并对校验中的 `apply`/`undo` 执行 `activeRunId` 并发互斥保护。
  - `build` 模式导出 `CODEGEN_ENABLED = false` 且不加载引擎，页面降级显示开发模式说明。
- **五步向导**：基本信息 → 字段设计 → 代码/Diff 预览与 ZIP 导出 → 写入与 SSE 校验时间线 → 结果摘要与历史记录撤销。
