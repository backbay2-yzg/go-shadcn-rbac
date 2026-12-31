# 2.3 一次 HTTP 请求的完整生命周期

> **一句话看懂**：当你点下浏览器里的「保存用户」按钮，这个请求并不会直接冲进数据库，而是像坐飞机过安检一样，按**严格固定的顺序**穿过后端的 **17 层中间件管道**。只要任何一层发现异常，立刻拦截返回标准 JSON，后面的关卡根本不用白忙活。

---

## 1. 17 层中间件管道全景图

在 `backends/go/internal/router/router.go` 中，全局中间件与受保护路由中间件的执行顺序**严格固定**：

```mermaid
flowchart TD
    REQ["收到 HTTP 请求<br/>例如 PUT /api/v1/system/users/1001"]

    subgraph GLOBAL["阶段一：全局基础与接入防护中间件 (所有路由必经)"]
        M1["1. RequestID<br/>生成或透传 X-Request-ID"] --> M2["2. Trace<br/>解析 W3C traceparent 链路 ID"]
        M2 --> M3["3. Locale<br/>解析 Accept-Language (zh-CN / en-US)"]
        M3 --> M4["4. Metrics<br/>记录 Prometheus 请求计数与耗时"]
        M4 --> M5["5. Logger<br/>输出结构化访问日志"]
        M5 --> M6["6. Recovery<br/>兜底捕获 panic 防止进程崩溃 (50000)"]
        M6 --> M7["7. CORS<br/>跨域白名单校验"]
        M7 --> M8["8. IPBlacklist<br/>拦截黑名单 IP (40300)"]
        M8 --> M9["9. RateLimit<br/>按 IP 限流防刷 (42900)"]
        M9 --> M10["10. APIAccessLog<br/>按需异步写入 sys_api_log"]
    end

    subgraph ROUTE["阶段二：路由级开关、鉴权与安全守卫 (受保护路由)"]
        M11["11. Feature<br/>校验 x-feature 开关，未开直接 40400"] --> M12["12. Auth<br/>校验 JWT + 检查 sess:revoked 黑名单 (40100/40101/40102)"]
        M12 --> M13["13. Audit<br/>非 GET 且 !NoAudit：脱敏并异步记录 sys_operation_log"]
        M13 --> M14["14. TenantGuard<br/>校验当前租户启用且未过期 (40301)"]
        M14 --> M15["15. Permission<br/>校验用户有效权限含 x-permission (40300)"]
        M15 --> M16["16. PasswordGuard<br/>需强制改密时拦截非白名单接口 (40303)"]
        M16 --> M17["17. MFAGuard<br/>角色要求 MFA 且未绑定时拦截 (40304)"]
    end

    HANDLER["业务 Handler -> Service -> GORM(tenant_plugin + DataScope) -> DB"]
    RESP["统一 JSON 信封返回浏览器"]

    REQ --> M1
    M10 --> M11
    M17 --> HANDLER
    HANDLER --> RESP
```

---

## 2. 为什么顺序不能随便乱调？（3 个极其精妙的工程设计）

很多初学者写中间件喜欢“想到哪个加哪个”，但在企业级系统里，顺序差一位就是安全漏洞或排查盲区：

### 精妙设计 ①：为什么 `Audit`（操作审计）排在 `TenantGuard` 和 `Permission` **之前**？
想象一个场景：某个员工试图越权调用 `DELETE /api/v1/system/users/999` 删同事账号，被 `Permission` 拦了下来返回 `40300`。
- **反例**：如果 `Audit` 写在 `Permission` 后面：这次**越权试探行为**完全没留痕迹！
- **本基座方案**：把 `Audit` 放在 `Auth` 之后、`TenantGuard` 和 `Permission` 之前：只要身份合法，**哪怕请求因为权限不足（`40300`）或租户停用（`40301`）被拦下，也会连同 `biz_code` 和错误原因一起记进 `sys_operation_log`**，安全审计滴水不漏！

### 精妙设计 ②：为什么 `Recovery` 排在 `RequestID`、`Logger` 之后，但在业务代码之前？
如果某个业务函数里不小心出现了空指针 `panic`：
- 因为 `Recovery` 包裹在外部，它能稳稳接住异常，打印堆栈日志并返回规范的 `50000` JSON，不会导致整个 Go 后端进程直接宕机；
- 又因为 `RequestID` 已经在前面执行过了，返回给前端的 `50000` 里依然带着同一个 `requestId`，运维拿它一搜日志秒定位出错代码行！

### 精妙设计 ③：为什么 `Feature` 排在 `Auth` 之前？
当一个可选模块（比如 `job` 定时任务）在配置里被关闭时，哪怕攻击者伪造请求去探测 `/api/v1/monitor/jobs`，`Feature` 在第一关就直接返回 `40400`（就像这个接口压根不存在），连认证和查库的算力都不浪费。

---

## 3. 中间件里怎么往后传数据？（`ctxkit` 上下文快递盒）

请求穿过 17 层中间件后，最后的业务 `Service` 怎么知道“当前登录的是谁、属于哪个租户、浏览器用什么语言”？

Go 语言标准库提供了 `context.Context`（像一个跟着请求一路往下传递的**快递盒**）。本项目把它封装成了强类型的 `internal/pkg/ctxkit`：

| 写入者 | 放进 `ctx` 盒子里的信息 | 读取方式 | 谁会用到它？ |
| :--- | :--- | :--- | :--- |
| `RequestID` / `Trace` | 请求唯一 ID、链路 Trace ID | `ctxkit.RequestID(ctx)` | 响应信封、日志、API 访问日志 |
| `Locale` | 当前请求语言（`zh-CN` / `en-US`） | `ctxkit.Locale(ctx)` | 参数校验报错、业务错误消息翻译 |
| `Auth` | `TenantID`、`UserID`、`Username`、`SessionID`、`Impersonated` | `ctxkit.TenantID(ctx)`、`ctxkit.UserID(ctx)` | **GORM 租户插件自动过滤**、权限计算、`created_by`、会话吊销 |
| `Permission` | 计算好的用户权限快照 `*perm.Snapshot` | `perm.SnapshotFrom(ctx)` | `perm.DataScope` 拼接 5 级数据权限 SQL |

::: details 概念小课堂：什么是「洋葱模型」中间件？
把每个中间件想象成一层洋葱皮：请求进来时，从外到内逐层执行“前置动作”（比如记录开始时间、校验 Token）；穿过最里面的业务 Handler 后，响应再从内到外原路返回，执行“后置动作”（比如算总耗时 `LatencyMs`、记录审计日志、上报 Prometheus 指标）。Gin 框架的 `c.Next()` 正是这个原理。
:::

---

## 4. 写操作审计脱敏机制（防密码进日志）

`Audit` 中间件会自动把请求体（Body）预览截断至最多 2000 字节存入 `sys_operation_log.request_body` 方便排错。为了防止用户密码、密钥明文躺进审计日志表，系统做了双重防护：
1. **自动递归脱敏**：所有 JSON 字段名包含 `password`、`passwd`、`secret`、`token`、`apikey`、`privatekey`、`recoverycode`、`verifycode`、`credential`（不区分大小写）的键值，自动替换为 `"******"`；
2. **高敏操作 `code` 脱敏**：在 MFA 绑定/校验、注册、重置密码、OAuth 绑定接口中，连 `code`（一次性验证码/授权码）也强制脱敏；非 JSON 原始请求体不落盘；
3. **有界异步落库**：写入操作扔给 `App.OperLogs` 后台异步队列，不拖慢接口响应，且服务停机时会先排空队列再关数据库。

---

## 延伸阅读与权威参考

- **Gin 中间件机制**：[Gin 官方文档 — 使用中间件（中文）](https://gin-gonic.com/zh-cn/docs/examples/using-middleware/)
- **Go `context.Context` 详解**：[Go 官方博客 — Go Concurrency Patterns: Context](https://go.dev/blog/context)
- **W3C Trace Context 标准**：[W3C Trace Context Specification](https://www.w3.org/TR/trace-context/)

看完请求全链路，下一篇我们拆开 Go 后端内部，看看它的框架和模块是如何优雅组织的：[2.4 Go 后端框架设计（Gin + GORM）](/architecture/04-backend-framework)。
