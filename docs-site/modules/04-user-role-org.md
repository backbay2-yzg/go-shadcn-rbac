# 4.4 用户、角色、部门、岗位与菜单管理

> **一句话看懂**：这是「系统管理」目录下日常用得最频繁的 **5 大核心基础模块**——搭好公司的组织树（部门 + 岗位）、定义好职位权限（角色 + 菜单按钮），再把员工录入进来（用户），整个后台就能运转起来！

- **所属契约 Tag**：`user`、`role`、`dept`、`post`、`permission`
- **对应前端页面**：`/system/users`、`/system/roles`、`/system/depts`、`/system/posts`、`/system/menus`

---

## 1. 五大模块协作全景图

```mermaid
flowchart LR
    DEPT["部门管理 (dept)<br/>树形组织 + ancestors 物化路径"] --> USER["用户管理 (user)<br/>CRUD / 导入导出 / 解锁 / 脱敏"]
    POST["岗位管理 (post)<br/>支持一人多岗"] --> USER
    MENU["菜单权限 (permission)<br/>全局 dir / menu / link / button 树"] --> ROLE["角色管理 (role)<br/>功能权限 + 5级 DataScope + requireMfa"]
    ROLE <-->|"双向分配成员"| USER
```

---

## 2. 用户管理（`user`）核心能力与安全机制

| 能力 | 权限码 | 业务细节与亮点 |
| :--- | :--- | :--- |
| **分页查询与多维筛选** | `system:user:list` | 支持关键词（跨库 `query.Like`）、状态、`deptId`（自动包含下级部门）、`postId` 组合筛选，完整接入 `DataScope` |
| **新增与账号配额校验** | `system:user:create` | 密码按租户策略校验 → `bcrypt` 哈希 → 事务内加锁校验 `max_users` 账号配额防超卖 |
| **敏感字段自动脱敏** | `system:user:viewSensitive` | 无该权限时手机号与邮箱自动脱敏（如 `138****5678`），编辑保存若原样回传脱敏值则智能忽略不覆盖原值 |
| **CSV 批量导入 / 导出** | `system:user:import` / `export` | 导入支持带 `deptId` 归属部门、逐行校验错误汇报与配额保护；导出防 CSV 公式注入（`csvx.Encode`） |
| **管理员重置密码 & 解锁** | `resetPwd` / `unlock` | 重置密码会自动置 `must_change_pwd = true` 并吊销对方全部会话；解锁立刻清除登录失败锁定计数 |
| **管理员重置 MFA** | `system:user:resetMfa` | 仅 `features.mfa` 开启时可用；**严禁重置自己**，防止绕过 MFA |
| **批量启停 / 删除** | `update` / `delete` | 均经 `perm.GuardTargetUsers` 保护，防止操作自己、平台内置超管或超出自身权限/数据范围的高位用户 |

---

## 3. 角色管理（`role`）核心能力与防提权机制

- **四合一操作弹窗**：基础信息（含 `requireMfa` 强制多因素开关）、功能权限分配（级联 `CheckboxTree`）、5 级数据权限分配（选 `custom` 时展示部门勾选树）、**角色成员管理**（直接从角色视角批量授权/取消用户）。
- **内置角色保护**：`super_admin`、`tenant_admin` 标记 `builtin = true`，禁止删除、禁止停用、禁止修改编码。
- **三重防提权红线**：
  1. 编辑角色功能权限时，所选权限必须是操作者本人权限的**子集**；
  2. 编辑数据范围时，不能授出比自己更宽的视野；
  3. 变更角色后自动调用 **`Perm.BumpCurrent(ctx)`** 毫秒级刷新权限缓存。

---

## 4. 部门管理（`dept`）与物化路径级联移动

部门采用树形表格展示（前端 `DataTable` 原生 `getChildren` 支持树展开）。最容易出 Bug 的场景是 **“把一个带有很多子部门的部门，整体拖动到另一个父部门底下”**：

```mermaid
flowchart LR
    subgraph BEFORE["移动前：后端组在研发中心下"]
        B1["总公司 (id=100, anc='0')"] --> B2["研发中心 (id=101, anc='0,100')"]
        B2 --> B3["后端组 (id=102, anc='0,100,101')"]
        B3 --> B4["Go小组 (id=103, anc='0,100,101,102')"]
    end

    subgraph AFTER["移动后：后端组划归产品部 (id=105)"]
        A1["总公司 (id=100, anc='0')"] --> A5["产品部 (id=105, anc='0,100')"]
        A5 --> A3["后端组 (id=102, anc='0,100,105')"]
        A3 --> A4["Go小组 (id=103, anc='0,100,105,102')"]
    end

    BEFORE -->|"单事务批量替换前缀 +<br/>Perm.BumpCurrent(ctx)"| AFTER
```

- **循环检测**：严禁把部门的父级改成自己或自己的子孙部门（防止死循环树）。
- **删除保护**：存在子部门或部门下仍有员工时，拒绝删除并返回 `40001`。
- **缓存联动**：部门层级变化会直接影响 `dept_and_child` 数据权限结果，因此移动部门后必调 `Perm.BumpCurrent(ctx)`！

---

## 5. 岗位管理（`post`）与菜单管理（`permission`）

### 岗位管理（`post`）
- 独立于部门的横切职级维度（例如“架构师”、“项目经理”、“研发工程师”），员工通过 `sys_user_post` 支持**一人多岗**；
- 删除岗位前强制检查 `sys_user_post` 引用，避免产生悬挂关联；提供 `/system/posts/options` 仅登录下拉选项接口。

### 菜单管理（`permission`，平台专属）
- 菜单管理页面标记为 **`platform_only = true`**（只有平台租户 `1` 能增删改全局菜单与按钮定义；普通租户仍可调用 `/system/permissions/options` 拉取本租户可见权限树去分配给角色）；
- 后端强制校验三级拓扑：`dir`/`menu`/`link` 只能挂在 `0` 或 `dir` 下；`button` 只能挂在 `menu` 下；
- 每次增删改全局菜单都会调用 **`Perm.BumpAll(ctx)`** 递增 `permver:global`，全平台租户即时生效！

::: details 概念小课堂：CSV 导出为什么需要防「公式注入（CSV Injection）」？
如果某个用户的昵称故意写成 `=CMD|' /C calc'!A0`，管理员导出用户 CSV 后用 Excel 一双击打开，Excel 会把它当公式执行导致安全风险！本项目的 `internal/pkg/csvx` 会自动识别以 `=`、`+`、`-`、`@` 开头的危险单元格并做安全转义，让运维放心用 Excel 打开导出报表。
:::

---

## 延伸阅读与权威参考

- **CSV 公式注入原理与防护**：[OWASP — CSV Injection](https://owasp.org/www-community/attacks/CSV_Injection)

单企业内的 5 大核心模块看完了，接下来看如何把一套系统秒变服务几百家客户的 SaaS 平台：[4.5 多租户与套餐配额体系](/modules/05-multi-tenant)。
