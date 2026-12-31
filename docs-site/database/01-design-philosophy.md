# 3.1 数据库设计哲学与 33 张表全景

> **一句话看懂**：好系统的 70% 功力藏在数据库表设计里。本基座共有 **33 张表**，全部严格遵守 **「7 全局表 + 26 租户表、雪花主键、毫秒软删除、零物理外键、成对 SQL 迁移」** 五大规范。把全部 33 张表塞进一张巨型 ER 图会糊成蜘蛛网，因此我们拆成了 **6 大业务域 ER 图**，让你像查地图册一样一目了然。

---

## 1. 33 张表全域分类鸟瞰图

```mermaid
flowchart TB
    ROOT["RBAC 基座 33 张表"]

    subgraph GLOBAL["7 张全局表 (无 tenant_id，全平台共用)"]
        G1["多租户元信息 (3)<br/>sys_tenant · sys_tenant_package<br/>sys_tenant_package_permission"]
        G2["全局权限树 (1)<br/>sys_permission"]
        G3["全局参数定义 (1)<br/>sys_config"]
        G4["平台定时任务 (2 · 可选 job)<br/>sys_job · sys_job_log"]
    end

    subgraph TENANT["26 张租户表 (必带 tenant_id，硬隔离)"]
        T1["RBAC 与组织岗位 (8)<br/>sys_user · sys_role · sys_dept · sys_post<br/>sys_user_role · sys_role_permission<br/>sys_role_dept · sys_user_post"]
        T2["安全认证与会话 (4)<br/>sys_user_session · sys_user_password_history<br/>sys_user_mfa · sys_user_social"]
        T3["参数覆盖·字典·文件 (5)<br/>sys_tenant_config · sys_dict_type<br/>sys_dict_data · sys_storage_config · sys_file"]
        T4["公告·站内信·通知 (6 · 可选)<br/>sys_notice · sys_notice_read · sys_message<br/>sys_notify_channel · sys_notify_template · sys_notify_log"]
        T5["三类审计日志 (3)<br/>sys_login_log · sys_operation_log · sys_api_log"]
    end

    ROOT --> GLOBAL
    ROOT --> TENANT
```

---

## 2. 小白必懂的 5 条建表设计哲学

### ① 为什么「不建数据库物理外键（`FOREIGN KEY`）」？
很多大学教材教建表要加 `REFERENCES`，但在真实企业互联网项目（包括阿里开发手册与若依生态）中通常**不建物理外键，改为应用层事务维护**：
- **性能与锁竞争**：物理外键在每次插入/更新时都会对父表加锁校验，高并发下极易产生死锁；
- **灵活度与回滚**：数据迁移、软删除、分库分表以及双库切换时，物理外键经常导致删表/导数据卡死；
- **代价与对策**：应用层必须在删除父记录前检查引用（如删部门前查有无子部门或员工），且迁移 `.down.sql` 回滚权限时必须按顺序清理关联表。

### ② 为什么主键全用「雪花 ID（`BIGINT`）」，禁止自增 ID？
- **防遍历探测**：自增 ID `1, 2, 3, 4` 会暴露你的用户规模和业务量，黑客顺着编号遍历接口；雪花 ID 是 64 位趋势递增整数（含时间戳 + 机器号 + 序列号），既有序（不破坏 B+ 树索引性能）又不可猜测；
- **多实例集群友好**：应用层直接生成 ID，不依赖数据库自增序列，PostgreSQL 与 MySQL 行为完全一致。

### ③ 软删除列统一 `deleted_at BIGINT NOT NULL DEFAULT 0`
- `0` 表示正常数据；删除时写入当前 Unix 毫秒时间戳。
- **凡是软删除表，所有业务唯一索引必须带上 `deleted_at`（租户表还必须带上 `tenant_id`）**，例如 `(tenant_id, username, deleted_at)`，保证“删掉的旧账号不占坑，重名立刻可重建”。

### ④ 统一状态枚举 `status SMALLINT NOT NULL DEFAULT 1`
全系统统一约定：**`1` = 启用 / 成功 / 已发布，`2` = 停用 / 失败 / 草稿**，绝不有的表用 `0/1`、有的表用 `Y/N` 造成混乱。

### ⑤ 权限 ID 千/百/个位号段规划（决策 D14）

`sys_permission` 是全系统菜单和按钮的根，采用**千位 = 一级目录、百位 = 菜单、个位 = 按钮**的清晰规划，把基座与你的业务彻底划清界限：

| ID 号段 | 归属 | 对应模块 |
| :--- | :--- | :--- |
| **`1000..1999`** | 基座保留 | 系统管理（用户 `1100`、角色 `1200`、菜单 `1300`、部门 `1400`、字典 `1500`、岗位 `1600`、参数 `1700`） |
| **`2000..2999`** | 基座保留 | 系统监控（在线用户 `2100`、登录日志 `2200`、操作日志 `2300`、定时任务 `2400`、服务监控 `2500`、缓存监控 `2600`、API 日志 `2700`） |
| **`3000..3999`** | 基座保留 | 租户管理（租户 `3100`、套餐 `3200`） |
| **`4000..4999`** | 基座保留 | 文件中心（文件管理 `4100`、存储配置 `4200`） |
| **`5000..5999`** | 基座保留 | 消息中心（公告 `5100`、站内信 `5200`、模板 `5300`、渠道 `5400`、发送日志 `5500`） |
| **`6000..6999`** | 基座保留 | 开发工具（API 文档 `6000`、Codegen Studio `6100`） |
| **`7000..9999`** | 基座预留 | 未来基座升级预留，业务勿占 |
| **`10000+`** | **你的业务专属** | **二次开发新增的业务模块一律从 `10000` 起步**（例如 `10000` 工单目录、`10100` 工单列表、`10101..10104` 按钮），未来拉取基座更新零 ID 冲突！ |

---

## 3. 33 张基座表全量速查索引

点击域链接直接跳去查看对应 ER 图与字段详解：

| 所属域 | 表数量 | 包含的表 |
| :--- | :---: | :--- |
| [3.2 RBAC 权限与组织岗位域](/database/02-er-rbac-org) | 9 张 | `sys_user`、`sys_role`、`sys_permission`、`sys_user_role`、`sys_role_permission`、`sys_dept`、`sys_role_dept`、`sys_post`、`sys_user_post` |
| [3.3 多租户与套餐配额域](/database/03-er-tenant) | 3 张 | `sys_tenant`、`sys_tenant_package`、`sys_tenant_package_permission` |
| [3.4 安全认证与会话域](/database/04-er-auth-security) | 4 张 | `sys_user_session`、`sys_user_password_history`、`sys_user_mfa`、`sys_user_social` |
| [3.5 参数、字典与文件存储域](/database/05-er-system-file) | 6 张 | `sys_config`、`sys_tenant_config`、`sys_dict_type`、`sys_dict_data`、`sys_storage_config`、`sys_file` |
| [3.6 消息公告与通知渠道域](/database/06-er-message-notify) | 6 张 | `sys_notice`、`sys_notice_read`、`sys_message`、`sys_notify_channel`、`sys_notify_template`、`sys_notify_log` |
| [3.7 审计日志与定时任务域](/database/07-er-monitor-job) | 5 张 | `sys_login_log`、`sys_operation_log`、`sys_api_log`、`sys_job`、`sys_job_log` |

::: details 概念小课堂：怎么看懂下一篇里的 ER 图线条符号（Crow's Foot 鸦脚表示法）？
ER 图两头的线条长得像小符号，记住这 3 种就彻底会看了：
- **`||`（两条竖线）**：有且仅有 **1 个**
- **`o{`（圆圈 + 鸡爪）**：**0 个或多个**
- **`|{`（竖线 + 鸡爪）**：**至少 1 个或多个**

例如 `sys_dept ||--o{ sys_user` 读作：“1 个部门可以包含 0 个或多个用户，1 个用户归属于 1 个部门”。
:::

---

## 延伸阅读与权威参考

- **ER 图与鸦脚符号速查**：[Mermaid 官方文档 — Entity Relationship Diagrams](https://mermaid.js.org/syntax/entityRelationshipDiagram.html)
- **雪花算法原理解析**：[Twitter Snowflake 原始设计思想（Wikipedia）](https://en.wikipedia.org/wiki/Snowflake_ID)

下面正式打开 6 大领域 ER 图的第一张也是最核心的一张：[3.2 RBAC 权限与组织岗位域（9 张表）](/database/02-er-rbac-org)。
