# 2.2 契约优先与统一通信协议

> **一句话看懂**：“契约优先（Contract-First）”就像装修前先签死设计图纸——**`contracts/openapi.yaml` 就是前后端唯一的图纸**。前端按图纸自动生成 TypeScript 类型，后端有自动化测试逐行检查自己有没有按图纸施工，谁偏离哪怕一个字母，CI 直接亮红灯！

---

## 1. 契约优先驱动全链路协作图

```mermaid
flowchart LR
    SPEC["唯一事实来源<br/>contracts/openapi.yaml<br/>(OpenAPI 3.1.0 · 161 接口)"]
    SPEC -->|"1. pnpm gen:api<br/>自动生成"| FE_T["前端类型文件<br/>web/src/api/schema.d.ts"]
    FE_T --> FE_API["web/src/api/types.ts<br/>& index.ts (零手写 DTO)"]
    SPEC -->|"2. TestRoutesMatchContract<br/>6 维自动硬校验"| GO_R["Go 后端路由表<br/>internal/router/router.go"]
    SPEC -->|"3. 开发态在线查看"| DOCS["/devtools/api-docs<br/>可视化接口文档"]
    SPEC -.->|"4. 可选替换后端"| OTHER["Java / Python 后端<br/>按同一份契约实现"]
```

### 契约中的 4 个企业级自定义扩展字段

标准 OpenAPI 描述路径和入参出参，本基座还额外约定了 4 个 `x-*` 扩展属性，把权限、开关、审计全部写进契约：

| 扩展字段 | 作用（大白话） | 示例 |
| :--- | :--- | :--- |
| **`x-permission`** | 调这个接口必须具备的权限码；写 `""` 代表“只要登录就行” | `x-permission: system:user:create` |
| **`security: []`** | 公开接口，不需要登录即可调用（如登录、验证码、租户识别） | `GET /api/v1/public/config` |
| **`x-feature`** | 绑定可选功能开关；开关未开时路由层直接返回 `40400` | `x-feature: mfa` / `x-feature: tenant` |
| **`x-audit: false`** | 显式声明某写接口不写入 `sys_operation_log`（共 13 个，如登录、标已读） | `POST /api/v1/auth/login` |

---

## 2. 统一响应信封与数据类型铁律

无论接口成功、参数填错、没权限、找不到资源还是服务器崩了，后端**永远返回同一套 JSON 外壳**：

::: code-group
```json [成功响应（HTTP 200）]
{
  "code": 0,
  "message": "ok",
  "data": {
    "items": [],
    "total": 0,
    "page": 1,
    "pageSize": 20
  },
  "requestId": "0194f3a1-8c2d-7e90-a1b2-c3d4e5f60708"
}
```

```json [参数校验失败（HTTP 400）]
{
  "code": 40000,
  "message": "参数校验失败",
  "data": null,
  "requestId": "0194f3a1-8c2d-7e90-a1b2-c3d4e5f60709",
  "errors": [
    { "field": "username", "message": "用户名长度不能少于 3 位" },
    { "field": "email", "message": "邮箱格式不正确" }
  ]
}
```
:::

### 必须牢记的 4 条数据格式铁律

1. **所有雪花 ID 一律是 `string`**：Go 端使用自定义 `types.ID`，JSON 序列化时自动加双引号（如 `"1829340192837465088"`），彻底避免浏览器 JS 精度截断（`Number.MAX_SAFE_INTEGER = 2^53 - 1` 仅 16 位）。
2. **所有时间一律 UTC ISO 8601**：后端和数据库永远存、传标准 UTC 时间（如 `"2026-12-30T08:30:00Z"`），前端再根据用户的 `timezone` 偏好格式化成北京时间或纽约时间。
3. **所有 JSON 字段统一 `camelCase`（小驼峰）**：如 `pageSize`、`deptId`、`createdAt`，绝不混用下划线。
4. **分页列表空结果必为 `[]` 而非 `null`**：防止前端执行 `data.items.map(...)` 时直接白屏崩溃。

---

## 3. 17 个 5 位业务错误码（`HHHNN`）全景表

错误码采用极易记忆的 **5 位数字编码 `HHHNN`**：前 3 位 `HHH` **严格等于 HTTP 状态码**，后 2 位 `NN` 细分具体业务原因。

| 业务码 | HTTP | Go 常量 | 触发场景（大白话） | 前端 `client.ts` 自动动作 |
| :---: | :---: | :--- | :--- | :--- |
| **`0`** | 200 | — | 一切顺利 | 自动解包返回 `data` |
| **`40000`** | 400 | `ErrValidation` | 表单字段没填对（附 `errors[]`） | `handleServerError(e, form)` 精准红字标到对应输入框下方 |
| **`40001`** | 400 | `ErrBusiness` | 违反业务规则（如删掉还有员工的角色） | 弹出顶部 Toast 错误提示 |
| **`40100`** | 401 | `ErrUnauthorized` | 没带 Token 或 Token 被篡改 | 清空本地令牌，跳回登录页 |
| **`40101`** | 401 | `ErrTokenExpired` | Access Token（15 分钟）自然过期 | **自动后台单飞调 `/auth/refresh` 换新票并无感重放原请求！** |
| **`40102`** | 401 | `ErrSessionInvalid` | 被管理员强踢、Refresh Token 过期或已登出 | 立即清空令牌并跳回登录页 |
| **`40103`** | 401 | `ErrBadCredentials` | 租户/账号/密码不对（或锁屏验证失败） | 提示凭证错误（登录防租户枚举） |
| **`40104`** | 401 | `ErrInvalidCaptcha` | 图形验证码或 Turnstile 验证失败/过期 | 自动刷新验证码让用户重填 |
| **`40105`** | 401 | `ErrMFARequired` | 需要二次验证（MFA）或挑战令牌过期 | 弹出/停留 MFA 6 位验证码输入界面 |
| **`40300`** | 403 | `ErrForbidden` | 登录了，但缺少接口需要的 `x-permission` | 提示“无权限操作” |
| **`40301`** | 403 | `ErrTenantDisabled` | 所在租户被停用或已过有效期 | 提示租户不可用 |
| **`40302`** | 403 | `ErrUserDisabled` | 当前用户账号已被停用 | 提示账号已停用 |
| **`40303`** | 403 | `ErrPasswordChangeRequired` | 密码被重置或超期，必须先改密 | **强制跳转 `/profile` 改密，拦截其余操作** |
| **`40304`** | 403 | `ErrMFASetupRequired` | 角色强制开启 MFA 但用户还没绑定 | **强制跳转 `/profile` 绑定 MFA，拦截其余操作** |
| **`40400`** | 404 | `ErrNotFound` | 记录不存在、**越权超出 DataScope**、未知路由或功能开关关闭 | 统一报“资源不存在”（不泄露越权数据存在性） |
| **`40900`** | 409 | `ErrConflict` | 唯一键冲突（如用户名、角色编码已存在） | 提示冲突原因 |
| **`42900`** | 429 | `ErrTooManyRequests` | 触发限流，或密码/MFA 连续输错被临时锁定 | 提示稍后再试 |
| **`50000`** | 500 | `ErrInternal` | 未预期的服务器内部异常 | 仅提示通用错误（真实报错栈记在服务端日志，不泄露给前端） |

::: details 概念小课堂：为什么后端要把 `40101` 和 `40102` 分得那么细？
如果后端全只返回一个笼统的 `401`：前端根本分不清“只是 15 分钟短令牌正常过期（可以悄悄刷新继续用）”，还是“管理员已经把你踢下线了（必须立刻赶回登录页）”。拆成 `40101` 和 `40102` 后，前端可以实现丝滑的无感续期，又能毫秒级响应强踢！
:::

---

## 4. 6 维契约一致性自动护栏

契约文档最怕“写完就过时”。本基座在 `backends/go/internal/router/contract_test.go` 写了 **`TestRoutesMatchContract`**，每次跑 `go test ./...` 都会把真实注册的 Gin 路由和 `contracts/openapi.yaml` 做 **双向 6 维比对**：
1. `Method + Path`（不能多路由，也不能少路由）
2. `OperationID`（操作唯一名完全一致）
3. `Public` ↔ `security: []`
4. `Perm` ↔ `x-permission`
5. `Feature` ↔ `x-feature`
6. `NoAudit` ↔ `x-audit: false`

同时 `preflight.mjs --strict` 与 CI 会检查 `web/src/api/schema.d.ts` 是否与 `contracts/openapi.yaml` 保持最新同步。

---

## 延伸阅读与权威参考

- **OpenAPI 3.1 规范**：[OpenAPI Initiative — OpenAPI Specification](https://spec.openapis.org/oas/latest.html)
- **为什么 JS 大整数会丢精度**：[MDN — `Number.MAX_SAFE_INTEGER`（中文）](https://developer.mozilla.org/zh-CN/docs/Web/JavaScript/Reference/Global_Objects/Number/MAX_SAFE_INTEGER)
- **ISO 8601 与 UTC 时间标准**：[Wikipedia — ISO 8601](https://zh.wikipedia.org/wiki/ISO_8601)
- **HTTP 状态码速查**：[MDN — HTTP 响应状态码（中文）](https://developer.mozilla.org/zh-CN/docs/Web/HTTP/Status)

搞懂了通信协议后，下一篇我们追踪一条真实的 HTTP 请求穿过后端 17 道关卡的全过程：[2.3 一次 HTTP 请求的完整生命周期](/architecture/03-request-lifecycle)。
