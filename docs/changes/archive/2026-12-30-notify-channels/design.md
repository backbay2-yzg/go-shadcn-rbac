# 3.2 邮件 / 短信渠道设计

## 1. 数据表与权限（`000019`）
- `sys_notify_channel`（全局表）：渠道配置，密钥 JSON 经 `security.EncryptString` 密文落库，预置 `default_email`（console）与 `default_sms`（console）。
- `sys_notify_template`（全局表）：唯一索引 `(code, locale, deleted_at)`，预置 `auth_verify_email` / `auth_verify_sms` 的 `zh-CN` 与 `en-US` 模板。
- `sys_notify_log`（租户表）：记录每次发送的渠道类型、驱动、模板编码、语言、接收人、渲染标题/正文、状态与错误信息。
- 权限（挂在 `5000` 消息中心，`feature = 'notify'`）：
  - `5300..5303` 消息模板（`/message/templates`，平台专属）
  - `5400..5403` 通知渠道（`/message/channels`，平台专属）
  - `5500..5501` 发送日志与触发发送（`/message/send-logs`，非平台专属，同步授权标准套餐 `package_id = 1`）
