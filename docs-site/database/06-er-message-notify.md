# 3.6 消息公告与通知渠道域（6 张表 ER 图）

> **一句话看懂**：消息中心包含 3 个彼此独立、可分别通过功能开关启停的模块——**通知公告（`notice`，1 对全租户广播）**、**站内信（`message`，点对点收件箱 + SSE 实时推送）**、**外部通知渠道（`notify`，发邮件与发短信）**。这 6 张表全部为租户表（均带 `tenant_id`）。

---

## 1. 6 张表 ER 实体关系图

```mermaid
erDiagram
    sys_notice {
        bigint id PK "雪花主键 (开关 notice)"
        bigint tenant_id "租户ID"
        varchar title "公告标题"
        varchar notice_type "公告类型 (如 announcement / maintenance)"
        text content "Markdown正文 (MySQL用MEDIUMTEXT)"
        text attachment_ids "JSON数组: 关联的sys_file ID列表(最多20个)"
        smallint status "1已发布 2草稿"
        timestamptz published_at "首次发布时间"
        bigint created_by "创建人ID"
        bigint deleted_at "软删除毫秒"
    }

    sys_notice_read {
        bigint tenant_id "租户ID"
        bigint notice_id PK,FK "公告ID"
        bigint user_id PK,FK "已读用户ID"
        timestamptz read_at "已读时间"
    }

    sys_message {
        bigint id PK "雪花主键 (开关 message)"
        bigint tenant_id "租户ID"
        bigint user_id FK "收件人用户ID"
        bigint sender_id "发件人ID (0=系统消息)"
        varchar sender_name "发件人姓名快照"
        varchar category "分类 (system / personal等)"
        varchar title "站内信标题"
        text content "消息内容"
        timestamptz read_at "已读时间 (NULL=未读)"
        bigint deleted_at "软删除毫秒"
    }

    sys_notify_channel {
        bigint id PK "雪花主键 (开关 notify)"
        bigint tenant_id UK "租户ID (1=平台兜底)"
        varchar code UK "渠道编码 如 default_email"
        varchar name "渠道名称"
        varchar channel_type "email / sms"
        varchar driver "console / smtp / twilio / aliyun / tencent"
        text config_json "AES-256-GCM密文JSON"
        boolean is_default "同类型默认渠道"
        smallint status "1启用 2停用"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_notify_template {
        bigint id PK "雪花主键 (开关 notify)"
        bigint tenant_id UK "租户ID (1=平台兜底)"
        varchar code UK "模板编码 如 auth_verify_email"
        varchar locale UK "语言 zh-CN / en-US"
        varchar channel_type "email / sms"
        varchar name "模板名"
        varchar subject "邮件主题"
        text content "模板正文 (含占位符变量)"
        varchar sign_name "短信签名覆盖"
        varchar provider_template_id "云厂商外部短信模板ID"
        smallint status "1启用 2停用"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_notify_log {
        bigint id PK "雪花主键 (开关 notify)"
        bigint tenant_id "租户ID"
        varchar channel_type "email / sms"
        varchar driver "实际执行驱动"
        varchar template_code "命中的模板编码"
        varchar locale "发送语言"
        varchar recipient "收件邮箱或手机号"
        varchar subject "渲染后主题(截断200字)"
        text content "脱敏后正文(验证码替换为******)"
        smallint status "1成功 2失败"
        varchar error_message "失败原因"
        timestamptz created_at "发送时间"
    }

    sys_notice ||--o{ sys_notice_read : "记录谁已读(幂等回执)"
    sys_notify_template }o--o{ sys_notify_channel : "发送时按 channel_type 动态匹配渠道"
    sys_notify_template ||--o{ sys_notify_log : "按 template_code 记录发送历史"
```

---

## 2. 6 张表里的 4 个精巧工程细节

1. **为什么公告已读用独立的 `sys_notice_read`，而站内信已读直接用 `sys_message.read_at`？**
   - **公告是“1 份对全租户所有人广播”**：一份公告有 1 条记录，几百个员工各自阅读时间不同，所以必须用中间回执表 `(notice_id, user_id)` 存每个人是否已读；
   - **站内信是“每个收件人独立 1 条记录”**：发给 5 个人就生成 5 条 `sys_message`，各自直接改自己的 `read_at` 字段、删自己的收件箱互不影响！
2. **MySQL 64KB `TEXT` 溢出防坑**：
   - Markdown 公告正文（契约允许 65536 字符）与发送日志正文在 PostgreSQL 用 `TEXT NULL`，在 MySQL 8.0+ 刻意升级为 **`MEDIUMTEXT NULL`**（最大 16MB），防止长中文 UTF-8 字符触发 MySQL `Error 1406: Data too long`。
3. **云短信合规双字段**：
   - 国内阿里云/腾讯云发短信必须报备“短信签名”和“外部模板 ID”，因此 `sys_notify_template` 原生支持 `sign_name`（留空则继承渠道默认签名）和 `provider_template_id`。
4. **验证码自动脱敏入日志**：
   - 发送登录/注册/找回密码验证码时，写入 `sys_notify_log` 前强制把 `code` 变量替换为 `"******"`，避免运维看日志顺手盗取用户验证码！

---

## 延伸阅读与权威参考

- **Server-Sent Events (SSE) 协议标准**：[MDN — 使用服务器发送事件（中文）](https://developer.mozilla.org/zh-CN/docs/Web/API/Server-sent_events/Using_server-sent_events)
- **SMTP 邮件协议基础**：[Wikipedia — Simple Mail Transfer Protocol](https://zh.wikipedia.org/wiki/%E7%AE%80%E5%8D%95%E9%82%AE%E4%BB%B6%E4%BC%A0%E8%BE%93%E5%8D%8F%E8%AE%AE)

最后看第六张 ER 图——记录系统运行脉搏的 [3.7 审计日志与定时任务域（5 张表）](/database/07-er-monitor-job)。
