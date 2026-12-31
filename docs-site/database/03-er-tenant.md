# 3.3 多租户与套餐配额域（3 张表 ER 图）

> **一句话看懂**：把这套 SaaS 系统想象成一栋写字楼——**`sys_tenant` 是入驻的每一家租户公司**，**`sys_tenant_package` 是物业提供的“标准版 / 专业版 / 企业版”套餐合同**，而 **`sys_tenant_package_permission` 规定了这个套餐能打开哪些房间的门**。这 3 张表全部都是**全局表**（不含 `tenant_id`），仅平台租户 `id = 1` 的管理员可管理。

---

## 1. 3 张表（及跨表联系）ER 实体关系图

```mermaid
erDiagram
    sys_tenant_package {
        bigint id PK "套餐ID (1=标准套餐)"
        varchar name UK "套餐名称"
        int max_users "套餐默认最大用户数 (0=不限制)"
        smallint status "1启用 2停用"
        varchar remark "备注"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_tenant_package_permission {
        bigint package_id PK,FK "套餐ID"
        bigint permission_id PK,FK "授权的全局权限ID"
    }

    sys_tenant {
        bigint id PK "租户ID (1=平台租户)"
        varchar code UK "租户编码 (如 platform / acme)"
        varchar name "租户名称"
        bigint package_id FK "绑定的套餐ID"
        varchar contact_name "联系人"
        varchar contact_phone "联系电话"
        int max_users "租户覆盖配额 (0=沿用套餐值)"
        timestamptz expire_at "过期时间 (NULL=永不过期)"
        smallint status "1启用 2停用"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_permission {
        bigint id PK "全局菜单与按钮权限ID"
        varchar code "权限码"
        boolean platform_only "仅平台可见"
        varchar feature "功能开关"
    }

    sys_tenant_package ||--o{ sys_tenant : "多个租户可购买同一套餐"
    sys_tenant_package ||--o{ sys_tenant_package_permission : "套餐包含权限清单"
    sys_permission ||--o{ sys_tenant_package_permission : "被套餐授权"
```

---

## 2. 平台租户 `id = 1` 与普通租户的本质区别

```mermaid
flowchart LR
    P["平台租户 (id = 1, code = 'platform')<br/>拥有 platform_only 菜单<br/>管理全局菜单/套餐/租户/定时任务/服务监控"]
    PKG["套餐过滤网关<br/>sys_tenant_package + package_permission"]
    T2["租户 A (id = 1001, code = 'acme')<br/>只看 tenant_id=1001 的数据<br/>且权限被所属套餐封顶"]
    T3["租户 B (id = 1002, code = 'beta')<br/>只看 tenant_id=1002 的数据<br/>与租户 A 彻底物理逻辑隔离"]

    P -->|"分配套餐与配额"| PKG
    PKG --> T2
    PKG --> T3
```

---

## 3. 3 张表核心字段与业务规则速查

| 表名 | 唯一索引 | 关键业务不变量 |
| :--- | :--- | :--- |
| **`sys_tenant_package`** | `uk_tenant_package_name (name, deleted_at)` | • 种子内置 `id = 1` 标准套餐；<br/>• 停用套餐后，绑定该套餐的所有普通租户可见权限立刻变空（`Perm.BumpPackage` 自动失效关联租户缓存）；<br/>• 新增非平台基座或业务权限时，迁移脚本必须同步授权给 `package_id = 1`（显式企业选配如 `files:storage:*` 除外） |
| **`sys_tenant_package_permission`** | 复合主键 `(package_id, permission_id)` | • 若套餐收缩取消了某项权限，即使租户内某角色曾勾选过该权限，也会因 `角色并集 ∩ 租户套餐` 计算公式**自动回收生效**！ |
| **`sys_tenant`** | `uk_tenant_code (code, deleted_at)` | • 固定保留 `id = 1, code = 'platform'`；<br/>• 系统保留编码 `platform / www / api / admin / app / static` 禁止注册创建；<br/>• **有效配额算法**：`tenant.max_users > 0` 时优先取租户覆盖值，否则取 `package.max_users`（为 `0` 表示不限）；<br/>• 停用/删除/过期时自动触发 `Session.RevokeTenant` 吊销该租户全部在线会话并通过 SSE 踢下线 |

::: details 概念小课堂：租户 `code` 为什么不能叫 `www` 或 `api`？
因为开启子域名模式时（比如根域名 `app.example.com`），系统会把租户编码拼在前面变成 `acme.app.example.com`。如果允许客户注册 `www` 或 `api` 当租户编码，就会和官网域名 `www.app.example.com` 或接口域名 `api.app.example.com` 撞车！所以后端预先把这 6 个保留词锁死了。
:::

---

## 延伸阅读与权威参考

- **SaaS 多租户数据隔离模式对比**：[Microsoft Azure Architecture — Multitenant Database Patterns](https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/approaches/storage-data)

接着看第三张 ER 图——守护登录会话、密码历史、MFA 与三方账号的 [3.4 安全认证与会话域（4 张表）](/database/04-er-auth-security)。
