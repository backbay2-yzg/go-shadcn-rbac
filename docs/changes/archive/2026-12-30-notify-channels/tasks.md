# 3.2 邮件 / 短信渠道任务清单

- [x] 演进 `contracts/openapi.yaml` 新增 `notify` 渠道、模板、发送与日志接口
- [x] 新增双库迁移 `000019_add_notify_module.{up,down}.sql`（3 张表 + 种子渠道/模板 + 权限 `5300..5501`）
- [x] 实现 `internal/pkg/notify/`（`console` / `smtp` / `twilio` / webhook 驱动 + 模板渲染）与 `internal/module/notify/` 及 `TestNotifyModule` 集成测试
- [x] 实现前端模板、渠道与发送日志 3 个页面（中英双语），编写 `docs/specs/notify.md`，通过全量验收并归档
