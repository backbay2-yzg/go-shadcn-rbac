# 4.9 邮件 / 短信通知渠道与多语言模板

> **一句话看懂**：系统要发注册验证码、找回密码邮件或业务告警短信时，不需要在业务代码里写死 SMTP 或阿里云 SDK——只需调用统一的 **`SendTemplate(code, locale, recipient, vars)`**，系统自动按「租户覆盖 → 平台兜底」找到对应语言模板和邮件/短信渠道，并把脱敏记录写入发送日志！

- **所属契约 Tag**：`notify`（开关 `features.notify`；自助注册/找回密码验证码接口也受此开关控制）
- **权限号段**：`5300..5303` 模板、`5400..5403` 渠道、`5500..5501` 发送日志（均授权标准套餐 `1`，平台也可通过自定义套餐按需裁剪）

---

## 1. 4 级模板解析与渠道兜底决策树

在多租户 + 多语言（`zh-CN` / `en-US`）环境下，“发一封注册验证码邮件”到底用哪个模板、走谁家的网关？看懂下面这张决策树，规则极其严谨：

```mermaid
flowchart TD
    START["调用 SendTemplate(tid, code, locale, vars)"]

    subgraph TPL["第一步：4 级模板解析优先级 (status=1)"]
        T1{"1. 本租户存在精确 (code, locale)?"}
        T1 -->|"启用"| HIT_T["命中模板"]
        T1 -->|"存在但被本租户主动停用 (status=2)"| STOP["直接报错停止!<br/>(尊重租户停用意图，不静默回退平台)"]
        T1 -->|"不存在"| T2{"2. 平台租户 1 存在启用 (code, locale)?"}
        T2 -->|"存在"| HIT_T
        T2 -->|"不存在"| T3{"3. 本租户存在同 code 任意启用语言?"}
        T3 -->|"存在"| HIT_T
        T3 -->|"不存在"| T4{"4. 平台租户 1 存在同 code 任意启用语言?"}
        T4 -->|"存在"| HIT_T
        T4 -->|"都不存在"| ERR["返回模板未找到"]
    end

    subgraph CH["第二步：渠道匹配优先级 (按 template.channel_type)"]
        C1["1. 本租户启用渠道 (is_default=true 优先)"] -->|"无"| C2["2. 平台租户 1 启用渠道 (默认优先)"]
        C2 -->|"无"| C3["3. 内置 ConsoleDriver (打印到后端日志，零依赖便于本地开发!)"]
    end

    START --> T1
    HIT_T --> C1
    C1 --> SEND["第三步：渲染变量 + 选短信签名(模板 signName > 渠道 signName)<br/>-> 经 netguard 防 SSRF 发信 -> 验证码脱敏写 sys_notify_log"]
```

---

## 2. 内置 5 大通知驱动一览

所有驱动都在 `backends/go/internal/pkg/notify/` 纯 Go 零重依赖实现，配置 JSON 统一 **AES-256-GCM 密文落库**：

| 渠道类型 | 驱动名 `driver` | 适用场景与关键特性 |
| :--- | :--- | :--- |
| 邮件 / 短信 | **`console`** | **本地开发与测试神器**！无需买短信包和配邮箱，发送的内容、验证码、签名与外部模板 ID 直接输出到 Go 控制台 `slog` 日志 |
| 邮件 (`email`) | **`smtp`** | 支持超时控制与上下文取消、拦截邮件头 `CR/LF` 注入、自动按 RFC 2047 编码中文主题防乱码 |
| 短信 (`sms`) | **`twilio`** | 海外短信首选，直连 Twilio Messages REST API，经 `netguard` 防 SSRF |
| 短信 (`sms`) | **`aliyun`** | 阿里云短信，支持自定义网关与 HMAC-SHA256 签名，透传 `signName`、`providerTemplateId` 与 `templateParams` |
| 短信 (`sms`) | **`tencent`** | 腾讯云短信，同样支持 HMAC-SHA256 签名与云端模板参数透传 |

---

## 3. 安全与稳定性硬护栏

1. **平台渠道零信息泄露**：普通租户未建自有邮件/短信渠道时，`GET /notify/channels` 返回一条 `inherited: true` 的只读平台兜底项，并**强制清零** `host`/`port`/`username`/`from`/`accountSid`/`endpoint`/`signName`/`hasSecret`，绝不泄露平台账号或网关地址。
2. **发送日志防盗码**：任何通过 `SendTemplate` 发送的模板若包含 `code` 变量（如登录/注册/重置密码 6 位验证码），写入 `sys_notify_log` 前强制把正文里的验证码替换成 `"******"`！
3. **防超大载荷与防截断报错**：`vars` 最多允许 50 个键、单值最长 1000 字符；写日志前按 UTF-8 安全截断主题（200 字）与正文（65000 字），MySQL 使用 `MEDIUMTEXT` 彻底避免 `Error 1406`。

::: details 概念小课堂：什么是「邮件头 CR/LF 注入」？
发邮件时，SMTP 协议靠换行符（`\r\n`，即 CR/LF）区分“主题（Subject）”和“收件人（To）/抄送（Cc）”。如果程序没过滤用户输入的换行符，黑客把邮件主题填成 `你好\r\nBcc: victim@xxx.com`，就能诱骗你的邮件服务器帮他群发垃圾邮件！本项目 `smtp` 驱动强制拦截所有头字段中的 `\r` 和 `\n`。
:::

---

## 延伸阅读与权威参考

- **邮件非 ASCII 主题编码标准**：[IETF RFC 2047 — MIME Message Header Extensions](https://datatracker.ietf.org/doc/html/rfc2047)
- **Twilio Messaging API 文档**：[Twilio SMS REST API Reference](https://www.twilio.com/docs/messaging/api)

最后一篇功能手册，带你全面掌控系统的后台巡检、定时机器人与 Prometheus 可观测性：[4.10 定时任务、审计监控与可观测性](/modules/10-monitor-job-observability)。
