# 3.1 消息中心 + SSE 推送设计

## 1. 数据模型与权限（`000018`）
- 表 `sys_message`：`id, tenant_id, user_id, sender_id, sender_name, category, title, content, read_at, created_at, updated_at, deleted_at`。
- 权限（挂在已有 `5000` 消息中心目录下，均标记 `feature = 'message'`、`platform_only = FALSE`，同步授权标准套餐 `package_id = 1`）：
  - `5200` `menu` `/message/inbox` `message:inbox:list`
  - `5201` `button` `message:inbox:send`
  - `5202` `button` `message:inbox:delete`

## 2. SSE Hub 设计
- `internal/service/sse/hub.go` 挂载于 `*app.App`（`a.SSE`），按 `(tenantID, userID, sessionID)` 管理非阻塞带缓冲通道（满则丢弃最旧/跳过，防止慢客户端阻塞业务请求）。
- `GET /message/stream` 返回 `Content-Type: text/event-stream`，立即发出 `connected` 事件并按 25s 发送 `: ping` 心跳，在请求取消时自动清理订阅。
- 前端使用 `fetch` + `ReadableStream` 携带标准 `Authorization: Bearer` 认证，避免 JWT 出现在查询参数与访问日志中。
