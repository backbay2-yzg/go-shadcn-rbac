# 2.5 React 19 前端框架设计

> **一句话看懂**：前端基于 **React 19 + Vite + TanStack Router + TanStack Query + Zustand + shadcn/ui + Tailwind CSS v4** 打造。它的三大核心设计是：**接口类型全自动生成（绝不手写）**、**一套 Pro CRUD 组件快速拼页面**、**路由守卫 + 多标签页 + 双语全自动联动**。

---

## 1. 前端整体分层架构图

```mermaid
flowchart TB
    subgraph ROUTING["1. 路由与全局守卫层 (src/routes/)"]
        R_PUB["公开路由: /sign-in · /sign-up · /forgot-password · /oauth/callback"]
        R_AUTH["_authenticated/route.tsx<br/>登录校验 + 403 菜单权限守卫 + 40303/40304 强制跳转 /profile"]
    end

    subgraph LAYOUT["2. 壳子与交互体验层 (src/components/layout/)"]
        SIDE["动态侧边栏菜单<br/>(来自 /auth/menus + i18n)"]
        TABS["多标签页 TabsBar<br/>(sessionStorage 保持)"]
        CMD["全局命令面板 Ctrl/⌘ + K"]
        SSE_C["全局 SSE 监听 + 公告铃铛 + 站内信角标 + 跨标签页锁屏"]
    end

    subgraph FEATURE["3. 业务页面与 Pro 组件层 (src/features/ & components/pro/)"]
        PAGES["业务功能模块 (system / tenant / files / message / monitor / devtools)"]
        PRO["10 个 Pro 通用组件<br/>PageHeader · FilterBar · DataTable(支持树表) · FormDialog · 10 表单字段 · CheckboxTree"]
        CAN["&lt;Can perm='...'&gt; 按钮级权限控制"]
    end

    subgraph DATA["4. 状态、数据请求与类型层 (src/stores/ & api/)"]
        STORE["Zustand AuthStore (令牌/用户信息/菜单路由索引)"]
        TQ["TanStack Query (自动缓存/刷新/全局 Toast 报错)"]
        CLIENT["Axios client.ts (注入 Token & Accept-Language · 40101 单飞自动刷新)"]
        SCHEMA["schema.d.ts (由 openapi.yaml 自动生成)"]
    end

    R_AUTH --> LAYOUT --> FEATURE --> DATA
    SCHEMA --> CLIENT --> TQ --> PAGES
```

---

## 2. 接口类型「唯一真相」三步链（绝不手写字段！）

传统前后端联调最痛苦的是后端改了个字段名，前端线上才报错。本基座通过 **OpenAPI TypeScript 代码生成**在**编译期**就能抓出所有前后端字段不匹配：

```mermaid
flowchart LR
    A["contracts/openapi.yaml"] -->|"pnpm gen:api"| B["web/src/api/schema.d.ts<br/>(禁止手改)"]
    B --> C["web/src/api/types.ts<br/>基于 components['schemas'] 导出别名"]
    C --> D["web/src/api/index.ts<br/>按 Tag 分组 (userApi/roleApi)<br/>方法名 = operationId"]
    D --> E["业务页面直接享有<br/>100% 精确类型提示与编译校验"]
```

---

## 3. 路由 403 守卫、受限态门控与多标签页闭环

为什么有些同学照着写了新页面、连 `super_admin` 访问都跳到了 `/403`？看懂下面这张守卫流程图，就永远不会踩坑：

```mermaid
flowchart TD
    NAV["用户访问受保护路径 P<br/>(例如 /system/users)"] --> Q1{"是否已登录且<br/>已加载 authStore?"}
    Q1 -->|"未登录"| LOGIN["跳转 /sign-in?redirect=P"]
    Q1 -->|"已登录"| Q2{"是否处于受限态?<br/>(mustChangePwd 或 mfaSetupRequired)"}
    Q2 -->|"是 且 P != /profile"| FORCE["强制重定向至 /profile<br/>并静默门控铃铛/SSE 非白名单请求"]
    Q2 -->|"否"| Q3{"P 是否在白名单内?<br/>(/ · /profile · /embed)"}
    Q3 -->|"是"| OK["放行渲染页面"]
    Q3 -->|"否"| Q4{"/auth/menus 中是否存在启用菜单<br/>path == P 或 P 以 menuPath + '/' 开头?"}
    Q4 -->|"存在"| OK
    Q4 -->|"不存在"| F403["拦截并跳转 /403<br/>(连 super_admin 也遵守此规则!)"]
```

**同时记住前端 2 层权限分工**：
- **页面级守卫**：由 `sys_permission` 里 `type = 'menu'` 的 `path` 决定（也同时用于多标签页 `tabs-bar.tsx` 解析页签标题）。
- **按钮级隐藏**：页面内所有写操作或敏感按钮都用 `<Can perm="system:user:create">...</Can>` 包裹；没有对应 `type = 'button'` 权限码的用户看不到按钮（即使绕过前端直接发请求，后端 `Permission` 中间件也会返回 `40300`）。

---

## 4. 表单与全局错误处理的丝滑闭环

前端使用 **Zod v4 + React Hook Form + TanStack Query**：

- **无表单操作（删除、启停、强踢）**：`src/main.tsx` 里的全局 `MutationCache` 会自动弹出 `toast.error`，业务代码完全不用重复写报错弹窗。
- **表单提交（新增/编辑）**：只需在 `useMutation` 加上两行固定写法：
  ```ts
  meta: { silent: true }, // 关闭全局通用 Toast，避免重复弹窗
  onError: (e) => handleServerError(e, form), // 40000 字段错自动标红到对应输入框，其他错再弹 Toast
  ```

---

## 5. 浏览器本地存储清单（排错速查）

当你想调试登录态、多标签页、租户模拟或语言切换时，打开浏览器 `F12 -> Application` 就能一眼看到所有规范命名的存储键：

| 存储位置 | Key 名称 | 作用 |
| :--- | :--- | :--- |
| **`localStorage`** | `rbac.accessToken` / `rbac.refreshToken` | 当前访问令牌与刷新令牌 |
| **`localStorage`** | `rbac.lastTenantCode` | 上次登录记住的租户编码 |
| **`localStorage`** | `rbac.sessionIdentity` | 跨标签页会话身份同步（含锁屏隔离校验） |
| **`localStorage`** | `rbac.locale` / `rbac.uiPrefs` | 用户语言（`zh-CN`/`en-US`）与主题/侧边栏/RTL 布局偏好 |
| **`sessionStorage`** | `rbac.tabs` | 当前标签页窗口打开的多页签历史 |
| **`sessionStorage`** | `rbac.impersonate.returnTokens` | 平台管理员“模拟租户视角”前暂存的原始管理员令牌（点退出模拟瞬间恢复） |
| **`sessionStorage`** | `rbac.oauth.{redirect,provider,mode}` | OAuth2 三方跳转回调上下文 |

::: details 概念小课堂：TanStack Query 和 Zustand 有啥区别？
初学 React 最容易把它们搞混！记住一句话：**服务端数据归 TanStack Query，纯前端状态归 Zustand**。
- 从后端查回来的用户列表、部门树、字典项（会过期、要缓存、要重新拉取）→ 放 **TanStack Query**；
- 侧边栏展没展开、开了哪几个多标签页、本地存了什么 Token → 放 **Zustand**。
:::

---

## 延伸阅读与权威参考

- **React 官方中文文档**：[React 中文文档（最新版）](https://zh-hans.react.dev/)
- **TanStack Router**：[TanStack Router Official Docs](https://tanstack.com/router/latest)
- **TanStack Query**：[TanStack Query Official Docs](https://tanstack.com/query/latest)
- **shadcn/ui**：[shadcn/ui Component Library](https://ui.shadcn.com/)
- **Vite 中文文档**：[Vite 下一代前端构建工具](https://cn.vitejs.dev/)

前端架构已打通！下一篇我们看看这套系统如何做到一套代码同时驾驭 PostgreSQL 和 MySQL：[2.6 双数据库等价架构（PG / MySQL）](/architecture/06-dual-database)。
