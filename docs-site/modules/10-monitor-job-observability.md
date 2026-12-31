# 4.10 定时任务、审计监控与可观测性

> **一句话看懂**：系统跑起来之后，得知道它**健不健康（服务/缓存监控 + Prometheus 指标）**、**谁在线（在线会话与强踢）**、**出了事怎么查（登录/操作/API 日志 + W3C 链路追踪）**、以及**日常脏活累活交给谁自动干（带分布式锁的平台定时任务）**。

- **所属契约 Tag**：`monitor`、`job`（开关 `features.job`）、服务/缓存监控（开关 `features.server-monitor`）

---

## 1. 平台定时任务（`job`）：白名单 + 双分布式锁时序图

在多台 Go 后端同时运行（高可用集群部署）时，定时任务最怕两个经典事故：
- **事故 A**：凌晨 3 点，3 台服务器同时触发同一个清理任务，把任务跑了 3 遍！
- **事故 B**：某任务还没跑完，运维又点了一次“立即执行”，两个协程撞车！

本基座用 **「分钟级调度锁 + 运行互斥锁 + 超时控制 + 优雅停机 WaitGroup」** 四重保护彻底消灭并发事故：

```mermaid
sequenceDiagram
    participant N1 as Go 实例 1 (Scheduler)
    participant N2 as Go 实例 2 (Scheduler)
    participant RED as Redis / Cache
    participant DB as Database (sys_job_log)

    Note over N1,N2: 凌晨 03:00 Cron 触发 log.cleanup
    N1->>RED: SetNX("job:lock:<id>:202612310300", "1", 90s)
    N2->>RED: SetNX("job:lock:<id>:202612310300", "1", 90s)
    RED-->>N1: 抢锁成功!
    RED-->>N2: 锁已存在，静默跳过 (避免重复跑)

    N1->>RED: SetNX("job:running:<id>", "1", defaultJobTimeout)
    Note over N1: 若此刻运维点“手动执行(RunNow)”，<br/>也会抢这把 running 锁并被安全拦截，绝不重叠执行!
    N1->>N1: 在 context.WithTimeout 下执行白名单处理器
    N1->>DB: 写入 sys_job_log (触发方式/耗时/结果/started_at)
    N1->>RED: Del("job:running:<id>") 释放运行锁
```

### 基座内置 4 个开箱白名单处理器

| 处理器名 (`handler`) | 作用（大白话） | 关键安全细节 |
| :--- | :--- | :--- |
| **`log.cleanup`** | 自动清理过期的登录日志、操作日志、API 日志与任务日志 | 保留天数读取动态参数 `audit.log.retentionDays`（默认 90 天） |
| **`session.cleanup`** | 清理 `sys_user_session` 中已过期或已吊销的历史会话 | 防止会话表无限膨胀 |
| **`tenant.expire`** | 扫描已超过 `expire_at` 的租户并执行到期停用与会话强踢 | 同步触发 `Tenants.Invalidate` 与 `Session.RevokeTenant` |
| **`tenant.expireRemind`** | 给即将到期的租户管理员发站内信提醒 | 先查 `features.message` 是否开启；按 UTC 日期用 `SetNX` 去重（25h）；时间统一标 `UTC` 消歧义 |

> **优雅停机保障**：服务收到 `SIGINT`/`SIGTERM` 停机信号时，先停止接受新任务并用 `sync.WaitGroup` 等所有在途任务安全跑完，最后才关闭缓存和数据库连接。

---

## 2. 实时监控与审计模块全景

| 页面路径 | 权限 / 开关 | 核心能力 |
| :--- | :--- | :--- |
| **工作台 `/` (`/dashboard/stats`)** | 仅登录 | 实时汇总本租户用户数、角色数、部门数、在线会话数与近 7 日登录趋势折线图 |
| **在线用户 `/monitor/online`** | `monitor:online:{list,kick}` | 查看当前活跃会话（IP、设备、登录时间、最近活跃）并一键强踢下线 |
| **登录日志 `/monitor/login-logs`** | `monitor:loginLog:*` | 审计成功/失败登录记录，支持筛选、CSV 导出、批量删除与清空 |
| **操作日志 `/monitor/operation-logs`** | `monitor:operLog:*` | 查看所有写操作（含鉴权失败 `40300`/`40301`）与自动脱敏后的请求体预览 |
| **API 访问日志 `/monitor/api-logs`** | `monitor:apiLog:list` | 需在动态参数开启 `audit.apiLog.enabled=true`；按 `request_id`/`trace_id` 排查慢请求 |
| **服务监控 `/monitor/server`** | 平台专属 · `server-monitor` | 实时查看 Go 运行时指标（Goroutine 数量、Heap 内存、GC 次数、CPU 核心数、运行时长） |
| **缓存监控 `/monitor/cache`** | 平台专属 · `server-monitor` | 查看缓存引擎信息（Memory / Redis）、按前缀检索键、查看值或手动删除缓存键 |

---

## 3. 云原生可观测性：Prometheus `/metrics` + W3C Trace Context

现代企业上线系统，离不开可观测性“三驾马车”（Metrics 指标、Logs 日志、Traces 链路追踪）。本基座原生开箱支持：

```mermaid
flowchart LR
    REQ["收到请求<br/>(可选带 traceparent 头)"] --> TR["Trace 中间件<br/>解析或生成 W3C TraceID<br/>写入响应头与 ctx"]
    TR --> MET["Metrics 中间件<br/>按规范化路由模板与 HTTP 方法<br/>记录请求计数与耗时直方图"]
    TR --> LOG["Logger & APIAccessLog<br/>每条日志自动携带 traceId + requestId"]
    PROM["Prometheus 采集器"] -->|"GET /metrics<br/>(prod 需 Bearer Token 或 X-Metrics-Token)"| MET
    PROM --> GRAF["Grafana 监控大盘与告警"]
```

- **防指标基数爆炸**：Metrics 统计使用 Gin 路由模板（如 `/api/v1/system/users/:id`）而非原始 URL（`/users/1001`、`/users/1002`），防止百万个用户 ID 把 Prometheus 内存打爆；
- **生产保护**：当 `app.env = prod` 时，必须同时配置 `observability.metricsToken` 且采集器在请求头携带 `Authorization: Bearer <token>` 或 `X-Metrics-Token: <token>` 才允许拉取 `/metrics`，防止敏感运行数据裸奔公网！

::: details 概念小课堂：什么是 Prometheus 和 W3C `traceparent`？
- **Prometheus（普罗米修斯）**：云原生时代最标准的开源监控数据库，每隔 15 秒来拉取一次你系统的 `/metrics` 文本数据，配合 **Grafana** 可以画出酷炫的 QPS、错误率、P99 响应时间实时仪表盘。
- **W3C `traceparent`**：分布式链路追踪的国际统一请求头格式（如 `00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01`），让前端网关、后端服务、下游接口共享同一个 `TraceID`，排查跨服务故障像顺藤摸瓜一样简单！
:::

---

## 延伸阅读与权威参考

- **Prometheus 入门指南**：[Prometheus Official — Getting Started](https://prometheus.io/docs/prometheus/latest/getting_started/)
- **W3C Trace Context 标准**：[W3C Trace Context Specification](https://www.w3.org/TR/trace-context/)

至此，系统全部 **18 大核心与扩展功能模块** 已经全部打通！接下来进入动手实操环节——教你如何用这套基座飞速开发你自己的业务功能：[5.1 手把手从零新增一个完整业务模块（工单实战）](/development/01-add-module-manual)。
