# 2.1 定时任务（可选模块 `job`）提案

- **Tier**: L
- **Status**: Archived
- **Created**: 2026-12-30
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.2 2.1)

## 目标

交付可选平台级定时任务模块 `job`（`x-feature: job`，`platform_only`）：采用零依赖标准 5 段 Cron 调度器 + 注册式安全处理器白名单（严禁反射调用任意方法）+ Cache `SetNX` 分布式防重锁，内置日志清理（`log.cleanup`）、过期会话清理（`session.cleanup`）、过期租户停用（`tenant.expire`），提供任务 CRUD、启停、立即执行与执行日志管理界面。
