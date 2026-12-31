# 4.8 通知公告、站内信与 SSE 实时推送

> **一句话看懂**：系统支持两类站内沟通——**通知公告（`notice`，管理员群发全租户，带 Markdown、附件与已读回执）** 与 **站内信（`message`，点对点发消息到员工收件箱）**；更棒的是内置了 **SSE（Server-Sent Events）全局实时推送通道**，发公告、发站内信、甚至管理员强踢下线都能**毫秒级主动推到浏览器**，不用前端傻傻地每隔几秒轮询！

- **所属契约 Tag**：`notice`（开关 `features.notice`）、`message`（开关 `features.message`）
- **核心代码位置**：`backends/go/internal/module/{notice,message}/`、`internal/service/sse/`、`web/src/features/message/{notices,inbox}/`

---

## 1. 通知公告（`notice`）业务与附件安全流程

通知公告权限号段 `5100..5104`（授权标准套餐 `1`），支持 **草稿（`status = 2`）** 与 **已发布（`status = 1`）** 两种状态，正文支持最大 65536 字符的 Markdown，最多挂载 20 个 `sys_file` 附件：

```mermaid
flowchart LR
    A["管理员撰写公告<br/>选附件 (biz_type='notice')"] --> B["后端 validateAttachments<br/>对所选 sys_file 执行 DataScope 校验<br/>(严禁偷绑他人无权访问的私有文件!)"]
    B --> C{"发布状态?"}
    C -->|"草稿 (status=2)"| DRAFT["仅后台可见<br/>附件不对非上传者暴露"]
    C -->|"已发布 (status=1)"| PUB["记录 published_at<br/>全租户顶栏铃铛 NoticeBell 出现红点!<br/>(若开启 message 则经 SSE 广播 notice 事件)"]
    PUB --> READ["员工点击查看 -> POST /message/notices/{id}/read<br/>幂等写入 sys_notice_read (x-audit: false)"]
```

---

## 2. 站内信与全局 SSE 实时事件流时序图（`message`）

### 为什么选 SSE 而不是 WebSocket？
后台管理系统的实时推送（来新站内信、发新公告、被强踢下线）本质上是 **「服务器 → 浏览器单向推送」**，而员工发消息直接走普通 HTTP `POST` 接口更利于复用现有的 17 层鉴权与审计中间件！
- **SSE（Server-Sent Events）** 基于原生标准 HTTP，天然穿过 Nginx/网关、自带重连机制、代码极其轻量，比维护双工 WebSocket 省心 10 倍！

```mermaid
sequenceDiagram
    actor B as 浏览器 (前端 InboxSSEStream)
    participant NG as Nginx 反向代理
    participant API as Go 后端 /api/v1/message/stream
    participant HUB as SSE Hub (按租户+用户分组)

    B->>NG: GET /api/v1/message/stream (Header 携带 Authorization: Bearer JWT)
    Note over NG: 关键配置：proxy_buffering off<br/>proxy_read_timeout 3600s
    NG->>API: 透传长连接 (仅需登录 x-permission: "")
    API->>HUB: 注册当前 (tenantId, userId, sessionId) 连接通道
    API-->>B: 立刻推送 event: connected (握手成功)

    loop 周期心跳
        API-->>B: 发送注释心跳保活，防止网关断开空闲连接
    end

    Note over HUB,B: 场景 A：同事发来站内信 (POST /message/inbox)
    HUB-->>B: 推送 event: message -> 前端顶栏信封角标实时 +1 并弹提示!

    Note over HUB,B: 场景 B：管理员发布新公告
    HUB-->>B: 推送 event: notice -> 前端顶栏铃铛实时刷新未读数!

    Note over HUB,B: 场景 C：管理员在「在线用户」点强踢 或 停用租户
    HUB-->>B: 推送 event: kick -> 前端立刻清空令牌跳回登录页!
```

---

## 3. 精细权限边界与受限态保护

1. **为什么 `/message/stream` 只需要登录（`x-permission: ""`），而收件箱列表需要 `message:inbox:list`？**
   因为即便某个员工没有「收件箱」菜单权限，他依然需要保持全局 SSE 连接来实时接收 **`kick`（强踢下线）** 和 **`notice`（新公告）** 事件！前端会对没有 `message:inbox:list` 权限的用户自动隐藏顶栏信封图标，也不去调 `/message/inbox/unread-count`，避免无谓的 `403` 弹窗。
2. **受限态门控**：当用户处于 `mustChangePwd`（`40303`）或 `mfaSetupRequired`（`40304`）受限态时，前端 `<InboxSSEStream />` 与 `NoticeBell` 自动暂停发起非白名单请求，彻底避免报错风暴。
3. **部署必看 Nginx 防缓冲**：如果你把系统挂在 Nginx 后面，发现站内信“过好久才一次性弹出来”，99% 是忘了给 `/api/v1/message/stream` 配 `proxy_buffering off;`（详见 [6.1 Docker 与 Nginx 生产部署](/operations/01-docker-deploy)）。

::: details 概念小课堂：为什么前端不用浏览器原生 `new EventSource()` 连 SSE？
浏览器自带的 `EventSource` 有个著名限制：**不能自定义 HTTP 请求头（没法传 `Authorization: Bearer <token>`）**！如果把 JWT 拼到网址 `?token=xxx` 里，Token 会明文暴露在 Nginx 访问日志和浏览器历史记录里，极其不安全！所以本系统前端用 `fetch` 流式读取（ReadableStream）手动解析 SSE，把 JWT 稳稳放在 `Authorization` 请求头里，安全又优雅！
:::

---

## 延伸阅读与权威参考

- **SSE 协议规范与浏览器用法**：[MDN — Server-sent events（中文）](https://developer.mozilla.org/zh-CN/docs/Web/API/Server-sent_events)
- **阮一峰 SSE 科普**：[阮一峰 — Server-Sent Events 教程](https://www.ruanyifeng.com/blog/2017/05/server-sent_events.html)

站内触达搞定了，下一篇看怎么给用户发外部邮件和手机短信：[4.9 邮件 / 短信通知渠道与多语言模板](/modules/09-notify-channels)。
