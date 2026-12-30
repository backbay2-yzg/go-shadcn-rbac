# 1.7 日志增强

- **Tier**: M
- **Status**: Archived
- **Created**: 2026-12-30
- **Affected Layers**: `contracts` / `db` / `backends/go` / `web`
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.1 1.7)

## 1. Goal

1. 新增登录日志与操作日志按钮权限（`2201..2202`, `2301..2302`）：导出 CSV（带 UTF-8 BOM 及多语言表头）、批量删除、清空日志（高危操作）。
2. 提供可复用的 `monitor.PurgeExpiredLogs(ctx, retentionDays)` 清理逻辑，供 2.1 定时任务按 `audit.log.retentionDays` 调用。
3. 前端 `DataTable` 扩展可选复选框多选能力，登录日志新增详情弹窗，双日志页接入导出 CSV、批量删除与清空按钮（双语 `zh-CN` / `en-US`）。

## 2. Execution Checklist

- [x] 更新 `contracts/openapi.yaml`（登录/操作日志导出、批量删除、清空接口与 `BatchIdsRequest`）
- [x] 新增成对迁移 `000009_add_log_permissions.{up,down}.sql`（PG + MySQL）与权限种子 `2201..2202`, `2301..2302`
- [x] 实现 Go `monitor` 导出/批量删除/清空/`PurgeExpiredLogs`、路由与集成测试 `TestLogEnhancements`
- [x] 更新前端 `client.ts`（`downloadBlob`）、`DataTable` 多选支持与双日志页增强
- [x] 通过 M 级验收（preflight、Go vet/unit/embedded PG、Web build/lint/test）、更新 `docs/specs/core-rbac.md` 并归档
