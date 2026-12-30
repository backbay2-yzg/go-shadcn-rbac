# 2.1 定时任务任务清单

- [x] 更新 `contracts/openapi.yaml`（`job` 标签与 8 个接口，声明 `x-feature: job`）
- [x] 新增成对迁移 `000010_add_job.{up,down}.sql`（PG + MySQL）与权限种子 `2400..2405`
- [x] 扩展 `cache.Cache` 支持 `SetNX` / 监控检查方法，实现 `internal/pkg/cron` 解析器与单测
- [x] 实现 Go `model.SysJob` / `model.SysJobLog`、`internal/module/job`（含 3 个内置处理器）、路由、服务端调度启动与 `TestScheduledJobs`
- [x] 生成前端类型并实现 `/monitor/jobs` 页面（CRUD / 启停 / 立即执行 / 执行日志弹窗）及双语文案
- [x] 完成 L 级验收（preflight、Go vet/unit/embedded PG、Web build/lint/test）、创建 `docs/specs/job.md` 并归档
