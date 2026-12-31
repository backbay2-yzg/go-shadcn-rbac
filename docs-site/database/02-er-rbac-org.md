# 3.2 RBAC 权限与组织岗位域（9 张表 ER 图）

> **一句话看懂**：这是整个管理系统的**心脏**——描述“公司有哪些部门和岗位、员工是谁、拥有哪些角色、每个角色能点哪些菜单按钮（功能权限）、以及能看到哪些部门的数据（数据权限）”。9 张表里只有 `sys_permission` 是全局表，其余 8 张均为租户隔离表。

---

## 1. 9 张表 ER 实体关系图（建议点击右上角「全屏放大」查看）

```mermaid
erDiagram
    sys_dept {
        bigint id PK "雪花主键"
        bigint tenant_id "租户ID"
        bigint parent_id "上级部门ID (根为0)"
        varchar ancestors "物化路径 如 0,100,101"
        varchar name "部门名称"
        int sort "排序"
        smallint status "1启用 2停用"
        bigint deleted_at "软删除毫秒"
    }

    sys_user {
        bigint id PK "雪花主键"
        bigint tenant_id UK "租户ID"
        bigint dept_id FK "所属部门ID"
        varchar username UK "登录账号"
        varchar password_hash "bcrypt密码哈希"
        varchar nickname "昵称"
        varchar email "邮箱"
        varchar phone "国际格式手机"
        varchar locale "语言偏好"
        varchar timezone "时区偏好"
        boolean must_change_pwd "是否强制改密"
        smallint status "1启用 2停用"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_post {
        bigint id PK "雪花主键"
        bigint tenant_id UK "租户ID"
        varchar code UK "岗位编码"
        varchar name "岗位名称"
        smallint status "1启用 2停用"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_user_post {
        bigint tenant_id "租户ID"
        bigint user_id PK,FK "用户ID"
        bigint post_id PK,FK "岗位ID"
    }

    sys_role {
        bigint id PK "雪花主键"
        bigint tenant_id UK "租户ID"
        varchar code UK "角色编码"
        varchar name "角色名称"
        varchar data_scope "5级数据权限"
        boolean builtin "是否内置角色"
        boolean require_mfa "是否强制开启MFA"
        smallint status "1启用 2停用"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_user_role {
        bigint tenant_id "租户ID"
        bigint user_id PK,FK "用户ID"
        bigint role_id PK,FK "角色ID"
    }

    sys_role_dept {
        bigint tenant_id "租户ID"
        bigint role_id PK,FK "角色ID"
        bigint dept_id PK,FK "自定义可见部门ID"
    }

    sys_permission {
        bigint id PK "权限ID (1000..9999基座 / 10000+业务)"
        bigint parent_id "父节点ID"
        varchar type "dir / menu / link / button"
        varchar title "标题"
        varchar i18n_key "国际化键"
        varchar code "权限码 如 system:user:list"
        varchar path "前端路由路径"
        varchar icon "Lucide图标名"
        boolean platform_only "仅平台租户可见"
        varchar feature "依赖功能开关名"
        smallint status "1启用 2停用"
        bigint deleted_at "软删除毫秒"
    }

    sys_role_permission {
        bigint tenant_id "租户ID"
        bigint role_id PK,FK "角色ID"
        bigint permission_id PK,FK "权限ID"
    }

    sys_dept ||--o{ sys_dept : "parent_id 自关联树"
    sys_dept ||--o{ sys_user : "包含员工"
    sys_user ||--o{ sys_user_post : "关联岗位"
    sys_post ||--o{ sys_user_post : "包含用户"
    sys_user ||--o{ sys_user_role : "分配角色"
    sys_role ||--o{ sys_user_role : "包含成员"
    sys_role ||--o{ sys_role_permission : "授权功能"
    sys_permission ||--o{ sys_role_permission : "被角色引用"
    sys_permission ||--o{ sys_permission : "parent_id 三级树"
    sys_role ||--o{ sys_role_dept : "custom 自定义部门"
    sys_dept ||--o{ sys_role_dept : "被自定义范围引用"
```

---

## 2. 核心设计巧思拆解

### 巧思 ①：`sys_dept.ancestors` 物化路径（如何 1 条 SQL 查出所有子孙部门？）

树形结构（总公司 → 研发中心 → 后端组 → Go 小组）如果在数据库里一层层递归查，写起来复杂而且慢。本基座采用经典的 **物化路径（Materialized Path）**，把每个部门的所有祖先 ID 用逗号串起来存在 `ancestors` 列里：

```mermaid
flowchart TD
    D1["总公司<br/>id=100 · parent_id=0<br/>ancestors='0'"] --> D2["研发中心<br/>id=101 · parent_id=100<br/>ancestors='0,100'"]
    D1 --> D5["市场部<br/>id=104 · parent_id=100<br/>ancestors='0,100'"]
    D2 --> D3["后端组<br/>id=102 · parent_id=101<br/>ancestors='0,100,101'"]
    D3 --> D4["Go 小组<br/>id=103 · parent_id=102<br/>ancestors='0,100,101,102'"]
```

**怎么查「研发中心 (`101`) 及其所有下级部门」？**
只需一条极速 SQL（走索引、PG/MySQL 完全通用，完全不用递归 CTE！）：
```sql
SELECT id FROM sys_dept
WHERE tenant_id = ? AND deleted_at = 0
  AND (id = 101 OR ancestors = '0,100,101' OR ancestors LIKE '0,100,101,%');
```
当管理员把“后端组”拖拽调整到“市场部”下时，后端会在事务内自动级联刷新它和所有子部门的 `ancestors`，并调用 `Perm.BumpCurrent(ctx)` 失效权限缓存！

### 巧思 ②：`sys_permission` 严格三级拓扑

`sys_permission` 一张表同时承担**左侧动态菜单树**和**后端接口按钮权限**：
- **`dir`（目录）**：如“系统管理”，可挂在根 `0` 或父 `dir` 下；
- **`menu`（菜单）** / **`link`（外链）**：只能挂在 `0` 或 `dir` 下（`menu` 下不能再套 `menu`），`menu.code` 同时就是该模块的**列表查询权限**（如 `system:user:list`）；
- **`button`（按钮）**：只能挂在 `menu` 下，用于 `<Can perm="...">` 与接口鉴权（如 `system:user:create`）。

---

## 3. 9 张表关键约束速查表

| 表名 | 范围 | 软删除 | 关键唯一索引与注意事项 |
| :--- | :---: | :---: | :--- |
| `sys_dept` | 租户 | 是 | 删除前校验无子部门且无员工归属 |
| `sys_post` | 租户 | 是 | `uk_post_code (tenant_id, code, deleted_at)`；删除前校验无 `sys_user_post` 引用 |
| `sys_user_post` | 租户 | 否 | 复合主键 `(user_id, post_id)`，支持一人多岗 |
| `sys_user` | 租户 | 是 | `uk_user_username (tenant_id, username, deleted_at)`；含 `pwd_changed_at`/`must_change_pwd` |
| `sys_role` | 租户 | 是 | `uk_role_code (tenant_id, code, deleted_at)`；内置角色 `builtin=true` 禁止删除/停用 |
| `sys_user_role` | 租户 | 否 | 复合主键 `(user_id, role_id)` |
| `sys_role_permission` | 租户 | 否 | 复合主键 `(role_id, permission_id)` |
| `sys_role_dept` | 租户 | 否 | 复合主键 `(role_id, dept_id)`，仅在角色 `data_scope = 'custom'` 时生效 |
| `sys_permission` | **全局** | 是 | `platform_only = true` 仅平台租户可见；`feature != ''` 受功能开关控制 |

---

## 延伸阅读与权威参考

- **数据库中存储树形结构的 4 种方案对比**：[Bill Karwin — Models for Hierarchical Data（SQL Antipatterns 经典演讲）](https://www.slideshare.net/billkarwin/models-for-hierarchical-data)

接着看第二张 ER 图——管理多公司、功能套餐与账号配额的 [3.3 多租户与套餐配额域（3 张表）](/database/03-er-tenant)。
