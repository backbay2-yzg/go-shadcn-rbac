# 3.2 邮件 / 短信渠道（模块 `notify`）提案

- **迭代编号**：3.2（L 级，可选模块 `notify`，默认关闭）
- **决策依据**：D11、D14、D17

## 目标
建立统一的多渠道外部通知引擎（邮件 + 短信），支持：
1. 可插拔 `Notifier` 驱动：`console`（零依赖默认，开发与 CI 离线可用）、`smtp`（标准库 `net/smtp`）、`twilio`（海外优先 HTTP API）、`aliyun` / `tencent`（国内可扩展短信驱动）；渠道密钥使用 AES-256-GCM 加密存储、接口脱敏展示。
2. 按语言区分的消息模板（`sys_notify_template`，支持 `zh-CN` / `en-US` 与 `{{var}}` 占位符渲染），预置验证码双语模板供 3.3 注册与找回密码复用。
3. 租户隔离的发送日志 `sys_notify_log` 与一键测试发送接口 `POST /notify/send`。
