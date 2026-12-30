# 2.2 服务与缓存监控（可选模块 `server-monitor`）

- **Tier**: M
- **Status**: Archived
- **Created**: 2026-12-30
- **Affected Layers**: `contracts` / `db` / `backends/go` / `web`
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.2 2.2)

## 1. Goal

1. 在可选模块 `server-monitor`（`platform_only = TRUE`，fail-closed）下提供服务运行时监控（主机信息、CPU/OS/Go Runtime、内存与 GC、数据库连接池状态）与缓存监控（Redis INFO 与按前缀键检索/删除，内存缓存模式平滑降级展示）。
2. 新增权限种子 `2500`（`/monitor/server`）、`2600..2601`（`/monitor/cache` 及删除键按钮）。
3. 实现前端 `/monitor/server` 与 `/monitor/cache` 双语页面。

## 2. Execution Checklist

- [x] 更新 `contracts/openapi.yaml`（`/monitor/server`, `/monitor/cache`, `/monitor/cache/keys` GET/DELETE，`x-feature: server-monitor`）
- [x] 新增成对迁移 `000011_add_server_monitor.{up,down}.sql`（PG + MySQL）与权限种子 `2500`, `2600..2601`
- [x] 实现 Go `monitor` 服务/缓存监控方法、路由与集成测试 `TestServerAndCacheMonitor`
- [x] 生成前端类型并实现 `/monitor/server` 与 `/monitor/cache` 页面及双语文案
- [x] 通过 M 级验收（preflight、Go vet/unit/embedded PG、Web build/lint/test）、更新规格并归档
