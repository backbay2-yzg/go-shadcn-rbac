# 2.8 代码生成 Web 界面设计

## 1. 权限与菜单（`000016`）
- `id = 6100`，`parent_id = 6000`（开发工具），`type = 'menu'`，`code = 'devtools:codegen:view'`，`path = '/devtools/codegen'`，`icon = 'Code'`，`sort = 1`，`platform_only = TRUE`，`feature = 'devtools'`。
- 不进入标准套餐 `package_id = 1`。

## 2. 开发态 Vite 插件与安全边界
- 核心中间件实现于 `tools/codegen/dev-middleware.mjs`（便于 Node 单测直接验证安全控制与路由行为）。
- `web/vite-plugin-codegen.ts` 通过虚拟模块 `virtual:rbac-codegen-token` 在 `serve` 阶段注入随机 32 字节 CSRF Token 与 `CODEGEN_ENABLED = true`；`build` 阶段导出 `CODEGEN_ENABLED = false` 且不加载 `dev-middleware.mjs`。
- 所有 `/__rbac/codegen/*` 请求校验：
  1. 来源 IP 为 loopback（`127.0.0.1` / `::1` / `::ffff:127.0.0.1`，除非 `RBAC_CODEGEN_ALLOW_REMOTE=1`）。
  2. `Origin` 若存在则必须为本机 loopback 域名。
  3. 必须携带 `X-RBAC-Codegen-Token`（SSE 流 `GET /runs/:runId/events` 支持 `?token=` 查询参数）。

## 3. 前端组件
- `web/src/features/devtools/codegen/client.ts`：强类型客户端 + SSE 订阅 + ZIP 下载。
- `web/src/features/devtools/codegen/index.tsx`：生产降级提示 + 开发态向导与历史面板。
- `web/src/routes/_authenticated/devtools/codegen.tsx`：TanStack Router 包装壳。
