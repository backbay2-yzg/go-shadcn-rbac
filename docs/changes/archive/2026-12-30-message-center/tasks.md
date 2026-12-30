# 3.1 消息中心 + SSE 推送任务清单

- [x] 演进 `contracts/openapi.yaml` 新增 `message` 标签与收件箱/SSE 接口
- [x] 新增双库迁移 `000018_add_message_center.{up,down}.sql`（`sys_message` + 权限 `5200..5202` + 标准套餐授权）
- [x] 实现 Go SSE Hub、`message` 模块，并在 `notice` 发布与 `monitor.Kick` 中联动推送事件，编写 `TestMessageCenterAndSSE` 集成测试
- [x] 实现前端 `/message/inbox` 页面、发送弹窗、顶栏未读徽标与 `SSEListener`（中英双语），编写 `docs/specs/message.md`，通过全量验收并归档
