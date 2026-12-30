# 2.1 定时任务设计

- 数据表：`sys_job`（全局软删表，种子内置 3 条运维任务）与 `sys_job_log`（全局执行日志表）。
- 权限 ID：`2400..2405`（`/monitor/jobs`，`Calendar`，`platform_only = TRUE`，`feature = 'job'`）。
- 调度器：`internal/pkg/cron` 零依赖解析器 + `internal/module/job` 注册式处理器表 + `cache.SetNX` 分钟级分布式锁；`cmd/server/main.go` 在 `features.Enabled("job")` 时启动后台调度循环并随优雅停机退出。
- 安全边界：仅允许平台租户访问，且处理器名称必须命中白名单注册表。
