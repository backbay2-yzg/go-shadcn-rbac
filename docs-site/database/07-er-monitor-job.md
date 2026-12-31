# 3.7 审计日志与定时任务域（5 张表 ER 图）

> **一句话看懂**：系统上线后，你必须能回答两个问题——**“谁在什么时候干了什么？”（3 张租户审计日志表）** 和 **“每天凌晨自动清理过期日志和提醒续费的机器人跑得怎么样？”（2 张全局定时任务表）**。

---

## 1. 5 张表 ER 实体关系图

```mermaid
erDiagram
    sys_login_log {
        bigint id PK "雪花主键 (租户表)"
        bigint tenant_id "租户ID"
        bigint user_id "用户ID (失败未知用户为0)"
        varchar username "尝试登录的账号"
        varchar ip "客户端真实IP"
        varchar user_agent "设备与浏览器UA"
        smallint status "1成功 2失败"
        varchar message "登录结果/失败原因"
        timestamptz created_at "登录时间"
    }

    sys_operation_log {
        bigint id PK "雪花主键 (租户表)"
        bigint tenant_id "租户ID"
        bigint user_id "操作人ID"
        varchar username "操作人账号"
        varchar method "HTTP方法 POST/PUT/DELETE"
        varchar path "请求路径"
        varchar operation "契约 OperationID"
        varchar permission "接口声明的权限码"
        int status_code "HTTP状态码"
        int biz_code "5位业务错误码 (0=成功)"
        int latency_ms "耗时(毫秒)"
        varchar ip "客户端IP"
        text request_body "截断2000B并自动脱敏的JSON"
        varchar error_message "脱敏后的错误信息"
        timestamptz created_at "操作时间"
    }

    sys_api_log {
        bigint id PK "雪花主键 (租户表)"
        bigint tenant_id "租户ID"
        bigint user_id "用户ID (公开接口为0)"
        varchar username "用户名"
        varchar method "含GET在内的全部HTTP方法"
        varchar path "请求路径"
        int status_code "HTTP状态码"
        int latency_ms "耗时(毫秒)"
        varchar ip "客户端IP"
        varchar request_id "X-Request-ID"
        varchar trace_id "W3C Trace ID"
        varchar error_message "异常信息"
        timestamptz created_at "请求时间"
    }

    sys_job {
        bigint id PK "雪花主键 (全局表 · 开关 job)"
        varchar name "任务名称"
        varchar handler "白名单处理器名 如 log.cleanup"
        varchar cron_expr "5段标准Cron表达式"
        varchar param "JSON或文本参数"
        smallint status "1启用调度 2暂停"
        timestamptz last_run_at "上次触发时间"
        bigint created_by "创建人ID"
        bigint deleted_at "软删除毫秒"
    }

    sys_job_log {
        bigint id PK "雪花主键 (全局表 · 开关 job)"
        bigint job_id FK "所属任务ID"
        varchar job_name "任务名称快照"
        varchar handler "执行的处理器名"
        varchar param "本次执行参数快照"
        varchar trigger_type "cron(定时) / manual(手动立即执行)"
        smallint status "1成功 2失败"
        text message "执行输出摘要或报错"
        int duration_ms "执行耗时(毫秒)"
        timestamptz started_at "开始时间 (带索引加速清理)"
        timestamptz finished_at "结束时间"
    }

    sys_job ||--o{ sys_job_log : "每次调度/手动触发产生一条执行流水"
```

---

## 2. 傻傻分不清？三类审计日志的清晰边界

很多新手看到 `sys_login_log`、`sys_operation_log`、`sys_api_log` 三个表会问：“它们不都是日志吗，为什么要拆成 3 张表？”

| 对比维度 | 登录日志 (`sys_login_log`) | 操作审计日志 (`sys_operation_log`) | API 访问日志 (`sys_api_log`) |
| :--- | :--- | :--- | :--- |
| **记录什么？** | 所有登录尝试（密码、MFA、OAuth，无论成功或输错密码） | 已登录用户的**写操作**（`POST`/`PUT`/`DELETE`，排除 13 个 `x-audit: false`） | 包括 **`GET` 查询**在内的**全量 API 访问** |
| **默认开关** | 始终开启 | 始终开启 | 受动态参数 `audit.apiLog.enabled` 控制（**默认 `false`**，避免写放大） |
| **核心用途** | 排查撞库爆破、查异常异地登录 | 合规审计：“谁改了角色、谁删了用户、谁越权失败了？” | 性能排障（慢接口分析）、根据 `trace_id` / `request_id` 串联全链路 |
| **是否记请求体** | 否（绝不记密码） | 是（UTF-8 截断 2000B + 自动脱敏密钥/验证码） | 否（轻量高吞吐） |
| **数据清理** | 均由内置定时任务 `log.cleanup` 按参数 `audit.log.retentionDays`（默认 90 天）自动清理 | 同左 | 同左 |

---

## 3. 定时任务表为何是「全局表」且「禁用任意反射」？

- **`sys_job` / `sys_job_log` 是全局表（平台专属 `platform_only = true`）**：定时任务清理的是全局日志/过期会话或全平台到期租户，不应交由普通租户随意创建后台协程消耗服务器 CPU。
- **白名单处理器机制**：`sys_job.handler` 只能从后端预注册的白名单里挑（内置 `log.cleanup`、`session.cleanup`、`tenant.expire`、`tenant.expireRemind`），彻底杜绝若依早期版本曾爆出的“反射执行任意类/命令注入（RCE）”高危漏洞！

::: details 概念小课堂：5 段 Cron 表达式怎么看？
本项目采用标准 5 段 Cron：`分 时 日 月 周`（用空格隔开）：
- `0 3 * * *` → 每天凌晨 3 点 0 分执行
- `*/15 * * * *` → 每隔 15 分钟执行一次
- `0 9 * * 1` → 每周一上午 9 点执行
记不住？用免费的在线神器 [Crontab.guru](https://crontab.guru/) 实时翻译！
:::

---

## 延伸阅读与权威参考

- **Cron 表达式可视化工具**：[Crontab.guru — The quick and simple editor for cron schedule expressions](https://crontab.guru/)
- **审计日志合规设计参考**：[OWASP — Logging Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html)

至此，全部 **33 张表** 的结构与关系你已经全部拿下！下一大章我们进入最贴近业务的 **18 大功能模块详尽手册**，用业务流程图和时序图逐个击破：[4.1 登录认证、双令牌轮换与锁屏](/modules/01-auth-session)。
