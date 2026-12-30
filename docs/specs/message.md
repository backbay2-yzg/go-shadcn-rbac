# 消息中心与 SSE 实时推送规格（`message`）

## 1. 功能开关与权限
- 可选模块 `features.message`（默认关闭，关闭时接口返回 `40400`，菜单隐藏）。
- 权限位于 `5000` 消息中心目录下：`5200`（`/message/inbox`、`message:inbox:list`）、`5201`（`message:inbox:send`）、`5202`（`message:inbox:delete`），均自动授权给标准套餐 `package_id = 1`。

## 2. 接口清单
- `GET /api/v1/message/inbox`：当前用户的站内信分页列表（含 `unreadCount`，支持 `unreadOnly`、`category`、`keyword`，需 `message:inbox:list`）。
- `GET /api/v1/message/inbox/unread-count`：当前用户未读站内信数量（返回 `{ unreadCount }`，需 `message:inbox:list`，供拥有收件箱权限用户的顶栏角标使用；无该权限时前端不发起请求并隐藏信封入口）。
- `POST /api/v1/message/inbox`：向本租户内一个或多个用户发送站内信（需 `message:inbox:send`），并实时推送 SSE `message` 事件。
- `POST /api/v1/message/inbox/read-all`：将当前用户所有未读站内信标为已读（需 `message:inbox:list`、`x-audit: false`）。
- `PUT /api/v1/message/inbox/{id}/read`：将单条站内信标为已读（需 `message:inbox:list`、`x-audit: false`）。
- `DELETE /api/v1/message/inbox/{id}`：删除当前用户的指定站内信（需 `message:inbox:delete`）。
- `GET /api/v1/message/stream`：SSE 事件流（仅需登录 `x-permission: ""`，支持 `Authorization: Bearer` 认证），承载全局 `connected`、`notice`、`kick` 及收件箱 `message` 实时事件与周期心跳（无 `message:inbox:list` 权限的用户仍保持流连接以接收 `kick`/`notice`，但忽略 `message` 提示）。
