# 3.1 消息中心 + SSE 推送（模块 `message`）提案

- **迭代编号**：3.1（L 级，可选模块 `message`，默认关闭）
- **决策依据**：D11、D14、D17

## 目标
提供租户隔离的站内消息收件箱与实时 SSE 推送中心：
1. 站内信表 `sys_message`（按 `tenant_id` 与 `user_id` 隔离），支持分页列表（返回实时 `unreadCount`）、发送站内信（单/多接收人）、单条/全部已读、删除。
2. 进程内线程安全 SSE 推送中枢 `internal/service/sse`，由 `GET /message/stream`（基于 `Authorization: Bearer` 头认证，不在 URL 泄漏令牌）持续向在线客户端推送实时事件：
   - `message`：收到新站内信
   - `notice`：租户发布新公告（与 1.6 联动）
   - `kick`：当前会话被管理员强制下线（与在线用户管理联动）
3. 前端提供 `/message/inbox` 收件箱页面、顶栏实时未读徽标与 `SSEListener` 全局事件订阅。
