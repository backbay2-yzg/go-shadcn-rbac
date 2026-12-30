# 定时任务活规格（Scheduled Jobs Specification）

本规格描述可选平台模块 `job` 的调度机制、安全边界与接口契约。

## 1. 功能开关、权限与安全边界

- 功能开关：`job`（fail-closed，关闭时所有 `/monitor/jobs*` 返回 `40400`，菜单隐藏）。
- 权限 ID：`2400..2405`（`/monitor/jobs`，`platform_only = TRUE`，`feature = 'job'`）。
- **禁止任意反射**：任务仅能选择在 `internal/module/job.Register` 白名单中注册的处理器（内置 `log.cleanup`、`session.cleanup`、`tenant.expire`、`tenant.expireRemind`），未知处理器返回 `40000`。
- **防重叠与多实例分布式锁**：
  - 后台调度器通过 `cache.SetNX("job:lock:<id>:<yyyyMMddHHmm>", "1", 90s)` 确保同一分钟多副本仅调度一次；
  - 定时触发（`Tick`）与手动立即执行（`RunNow`）共享 `job:running:<id>` 互斥锁（`SetNX`，TTL 为 `defaultJobTimeout`），且 `RunNow` 同样施加 `context.WithTimeout` 防止长耗时任务无限挂起或并发重叠执行。
- **优雅停机与执行日志索引**：
  - `StartScheduler(ctx, a)` 使用 `sync.WaitGroup` 追踪全部在途任务协程并返回等待函数，服务关闭时先等待运行中任务结束再执行 `App.Close()` 与 `db.Close()`；
  - `sys_job_log` 维护 `idx_job_log_started (started_at)` 索引以加速按时间清理与分页查询。
- **内置租户到期提醒（`tenant.expireRemind`）**：
  - 执行前校验 `Features.Enabled("message")`，未开启站内信模块时安全跳过；
  - 按租户按 UTC 日期通过 `SetNX("job:remind:tenant:<tid>:<yyyyMMdd>", "1", 25h)` 去重，避免重复打扰；
  - 提醒内容中的到期时间统一显式格式化为 `2006-01-02 15:04 UTC` 消除跨时区歧义。
