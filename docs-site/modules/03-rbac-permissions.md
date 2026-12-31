# 4.3 RBAC 功能权限与 5 级数据权限（DataScope）

> **一句话看懂**：权限管理要解决两个完全不同的问题——**“你能不能点这个菜单/按钮？”（功能权限）** 和 **“点进去以后，表格里能看到哪些部门的数据？”（5 级数据权限 DataScope）**。本篇用一张公式图 + 一张决策树把它们彻底讲透！

- **所属契约 Tag**：`permission`、`role`
- **核心代码位置**：`backends/go/internal/service/perm/`、`web/src/components/auth/can.tsx`、`web/src/routes/_authenticated/route.tsx`

---

## 1. 功能权限计算公式（核心中的核心！）

记住这句贯穿全系统的铁律公式：

> **普通用户的有效功能权限 = 用户所有启用角色的权限并集 ∩ 当前租户的可见权限全集**

为什么不是“把角色权限全给用户就完了”？看下面这张全景计算流程图你就秒懂：

```mermaid
flowchart TD
    ALL["全局 sys_permission 表<br/>(status = 1 且父祖先均启用)"] --> F1["过滤 1: 功能开关<br/>featuresvc.Enabled(p.Feature)"]
    F1 --> F2{"过滤 2: 是否平台租户 (tid=1)?"}
    F2 -->|"是"| VIS["当前租户可见权限全集<br/>VisiblePermissions(tid)"]
    F2 -->|"否 (普通租户)"| F3["排除 platform_only = true<br/>(如租户管理/菜单管理/定时任务)"]
    F3 --> F4{"多租户已开启?"}
    F4 -->|"是"| F5["取交集 ∩ 租户启用套餐授权<br/>(sys_tenant_package_permission)"]
    F4 -->|"否"| VIS
    F5 --> VIS

    USER["发起请求的用户"] --> ROLE{"检查用户的启用角色<br/>(sys_role.status = 1)"}
    ROLE -->|"平台租户 + super_admin"| SA["超级管理员<br/>拥有全部可见权限 (返回 ['*'])"]
    ROLE -->|"包含 tenant_admin"| TA["租户内置管理员<br/>自动拥有 VisiblePermissions(tid) 全部权限"]
    ROLE -->|"普通角色集合"| UNION["取所有启用角色<br/>sys_role_permission 的并集"]

    UNION --> INTER["交集运算 ∩"]
    VIS --> INTER
    INTER --> SNAP["生成用户权限快照 Snapshot<br/>写入版本化缓存 perm:<tid>:<gver>:<tver>:<uid>"]
```

### 这个公式带来的 3 大企业级好处
1. **租户套餐一键生效**：某客户从“企业版”降级为“基础版”去掉了“存储配置”权限，系统**不需要去改该租户底下几十个角色**，因为最后一步做了 `∩ 租户套餐`，权限瞬间自动回收！
2. **父目录停用级联闭合**：停用“消息中心”目录，底下所有子菜单和按钮自动全部失效；如果 `notice`/`message`/`notify` 三个子模块开关全关，`/auth/menus` 会自动剪枝把空的“消息中心”目录隐藏，绝不留下尴尬的空文件夹！
3. **前后端 3 层严密闭环**：
   - **侧边栏菜单**：`/auth/menus` 只返回用户有权访问的 `dir`/`menu`/`link` 树；
   - **前端路由 403 守卫**：手动在浏览器地址栏输无权访问的 URL，直接拦回 `/403`；
   - **按钮 `<Can perm="...">` + 后端 `Permission` 中间件**：前端隐藏无权按钮，后端再按 `x-permission` 严格兜底，即使拿 Postman 绕过前端也直接返回 `40300`！

---

## 2. 5 级数据权限（DataScope）全图解

**生活类比**：同样打开「用户管理」或「文件中心」页面——
- **CEO（`all`）** 打开能看到全公司 500 人的档案；
- **研发总监（`dept_and_child`）** 打开只能看到研发中心及旗下后端组、前端组、测试组的档案；
- **后端组长（`dept`）** 只能看到后端组自己人；
- **兼职项目经理（`custom`）** 被特批可以看“产品部 + 设计部”两个跨部门档案；
- **普通实习生（`self`）** 只能看到自己本人创建或归属的那几条记录！

### 5 级 DataScope 对照表与自动生成的 SQL

| `data_scope` 值 | 中文名 | 权限范围大白话 | 底层自动拼接的过滤语义 |
| :--- | :--- | :--- | :--- |
| **`all`** | 全部数据 | 畅通无阻（同租户内全看） | 不追加过滤条件 |
| **`dept_and_child`** | 本部门及以下 | 自己所在部门 + 所有下级子孙部门 | 查 `sys_dept.ancestors` 算出部门 ID 集合 → `dept_id IN (...)` |
| **`dept`** | 仅本部门 | 只看自己直属的那个部门 | `dept_id IN (user.dept_id)` |
| **`custom`** | 自定义部门 | 角色在 `sys_role_dept` 勾选的指定部门集合 | `dept_id IN (勾选部门ID集)` |
| **`self`** | 仅本人 | 只看自己创建/归属的记录 | `created_by = user.id`（用户表自身为 `sys_user.id = user.id`） |

### 多角色叠加如何计算？（并集优先，绝不误伤！）

如果张三同时身兼 **“前端组长（`dept`）”** 和 **“安全审计员（`custom`: 运维部）”** 两个角色，系统**取并集**（视野做加法，不会互相抵消）：

```mermaid
flowchart TD
    S["读取用户权限快照 Snapshot"] --> Q1{"SuperAdmin 或<br/>任一启用角色为 all?"}
    Q1 -->|"是"| ALL["不追加过滤 (可见本租户全量)"]
    Q1 -->|"否"| MERGE["合并所有部门型角色解析出的部门 ID 集合 -> DataDeptIDs<br/>若任一角色为 self -> 置 DataSelf = true"]
    MERGE --> Q2{"DataDeptIDs 与 DataSelf<br/>有何有效条件?"}
    Q2 -->|"两者都有"| BOTH["WHERE (tbl.dept_id IN (DataDeptIDs) OR tbl.created_by = uid)"]
    Q2 -->|"仅有 DataDeptIDs"| ONLYD["WHERE tbl.dept_id IN (DataDeptIDs)"]
    Q2 -->|"仅有 DataSelf 且 ownerColumn 非空"| ONLYS["WHERE tbl.created_by = uid"]
    Q2 -->|"两者皆空 (默认拒绝 Fail-Closed)"| NONE["WHERE 1 = 0 (一条都不给看!)"]
```

---

## 3. 列表与单条同步保护（防 ID 猜测越权）

在 Go 后端接入数据权限只需要一行极其优雅的 GORM Scope：
```go
db.From(ctx).Model(&model.User{}).
    Scopes(perm.DataScope(ctx, "sys_user.dept_id", "sys_user.id"))
```

::: warning 极其重要的安全规范：必须同时挂在 `List` 和单条 `load` 上！
很多粗心的系统只在「分页列表」加了数据权限，结果黑客直接把 URL 改成 `GET /api/v1/system/users/999` 或 `DELETE /api/v1/system/users/999` 就越权改掉了别部门的员工！
本基座强制要求在 **`List` 列表查询** 与 **单条 `load(ctx, id)`（供详情/编辑/删除共用）** 中同步挂载 `perm.DataScope`，越权访问单条 ID 一律返回 **`40400`**，连对方记录存不存在都不透露！
:::

::: details 概念小课堂：RBAC 和 ABAC 有啥区别？
- **RBAC**（基于角色）：看你是什么职位（角色），决定你能进哪些门（功能权限）。
- **ABAC**（基于属性）：看你的属性（如部门、创建人）和数据的属性是否匹配。
本系统的 **「RBAC 功能权限 + 5 级 DataScope 数据权限」** 正是企业级后台最黄金的实用组合——既享受 RBAC 易管理的好处，又拥有按部门/本人精准隔离数据的能力！
:::

---

## 延伸阅读与权威参考

- **RBAC 经典模型层级（RBAC0–RBAC3）**：[NIST RBAC Standard (INCITS 359)](https://csrc.nist.gov/projects/role-based-access-control)
- **水平越权与垂直越权（IDOR / BOLA）防护**：[OWASP API Security Top 10 — Broken Object Level Authorization](https://owasp.org/API-Security/editions/2023/en/0xa1-broken-object-level-authorization/)

吃透权限引擎后，下一篇看最常用的 5 个核心管理模块：[4.4 用户、角色、部门、岗位与菜单管理](/modules/04-user-role-org)。
