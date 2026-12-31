# 2.6 双数据库等价架构（PostgreSQL / MySQL）

> **一句话看懂**：现实中有的公司指定用 **PostgreSQL**，有的老项目全线是 **MySQL 8.0**。本基座通过 **「成对纯 SQL 迁移 + 零方言业务 SQL + 自动化成对测试」**，让你只需改配置里的 `database.driver`，就能在两套顶级开源数据库间无缝切换！

---

## 1. 为什么不用 ORM 自动建表（`AutoMigrate`），而坚持写纯 SQL 迁移？

很多教程教新手用 GORM 的 `db.AutoMigrate(&User{})` 一键建表，看起来爽，但在正式企业项目里隐患极大：
- **无法安全回滚**：改坏了字段想退回上一版无能为力；
- **不支持跨语言复用**：如果你把后端换成 Java（MyBatis/JPA）或 Python（SQLAlchemy），GORM 自动建表的规则根本带不走；
- **复杂索引与种子数据难控**：像“软删除组合唯一索引”、“101 条初始化菜单权限种子”都需要精准可控的 SQL。

因此本基座坚持 **「纯 SQL 版本化迁移」**：

```mermaid
flowchart LR
    DEV["研发新增变更<br/>(例如 000027_add_ticket)"] --> PG["db/migrations/postgres/<br/>000027_add_ticket.up.sql<br/>000027_add_ticket.down.sql"]
    DEV --> MY["db/migrations/mysql/<br/>000027_add_ticket.up.sql<br/>000027_add_ticket.down.sql"]
    PG --> TEST["双保险校验<br/>1. preflight.mjs 静态成对检查<br/>2. TestMigrationsParity 单元测试<br/>3. CI 同时跑 PG16 + MySQL8 端到端测试"]
    MY --> TEST
```

目前基座已经累积 **`000001`–`000026` 共 26 组（每库 52 个）成对迁移文件**，建齐全部 33 张表与 101 条权限种子。

---

## 2. PostgreSQL 15+ vs MySQL 8.0+ 八大方言对照表

编写或阅读双库迁移 SQL 时，只要掌握下面 8 条对照规律，就能写出 100% 等价的双库脚本：

| 对比维度 | PostgreSQL 15+ (`postgres/`) | MySQL 8.0+ (`mysql/`) | 避坑提醒 |
| :--- | :--- | :--- | :--- |
| **主键生成** | `BIGINT PRIMARY KEY` | `BIGINT NOT NULL PRIMARY KEY` | **禁用** `SERIAL` / `AUTO_INCREMENT`，全由应用层雪花算法生成 |
| **建表尾部** | 标准 `;` 结尾 | 必带 `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;` | 避免 MySQL 默认字符集存不了 Emoji 或多语言字符 |
| **非空时间列** | `TIMESTAMPTZ NOT NULL DEFAULT now()` | `DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)` | MySQL **禁止**加 `ON UPDATE`，统一由应用写 UTC 时间 |
| **可空时间列** | `TIMESTAMPTZ NULL` | `DATETIME(3) NULL` | 精度保留毫秒（`(3)`） |
| **布尔列 (DDL)** | `BOOLEAN NOT NULL DEFAULT TRUE` | `TINYINT(1) NOT NULL DEFAULT 1` | DML 插入时两库均可直接写 `TRUE` / `FALSE` |
| **长文本 / JSON** | `TEXT` 可设默认值 | `TEXT` / `MEDIUMTEXT` / `JSON` **严禁设 `DEFAULT`**，写 `NULL` | 公告正文/通知日志在 MySQL 选 `MEDIUMTEXT` 防止 64KB 溢出 |
| **唯一索引** | `CREATE UNIQUE INDEX uk_x ON tbl (...);` | 表内 `UNIQUE KEY uk_x (...)` 或 `CREATE UNIQUE INDEX` | 软删表**必须**把 `deleted_at` 放进唯一索引！ |
| **删除索引 (`.down.sql`)** | `DROP INDEX IF EXISTS uk_x;` | `DROP INDEX uk_x ON tbl;` | MySQL 的 `DROP INDEX` **不支持 `IF EXISTS`** |

---

## 3. 两个极其巧妙的跨库设计细节

### 细节 ①：为什么软删除列用 `deleted_at BIGINT DEFAULT 0`，而不是 `TIMESTAMPTZ NULL`？

这是新手最容易踩的大坑！看个真实场景：
- 假设你建了唯一索引 `(tenant_id, username, deleted_at)`，如果未删除的记录 `deleted_at` 存 `NULL`：
  - 在标准 SQL 里 **`NULL != NULL`**！于是同一个租户下居然可以插入两个**都未删除的 `zhangsan`**，唯一索引直接失效！
- 如果改为用 **`BIGINT NOT NULL DEFAULT 0`**（未删除为 `0`，删除时写入当前毫秒时间戳如 `1767158400123`）：
  - 未删除的记录全都是 `(1, 'zhangsan', 0)` → **同租户绝不可能重名！**
  - 删除后变成 `(1, 'zhangsan', 1767158400123)` → **立刻可以重新注册一个新的 `zhangsan`，而且删 10 次历史记录之间毫秒时间戳也互不冲突！**
  - 更妙的是，PostgreSQL 和 MySQL 对 `BIGINT = 0` 的索引行为**100% 一致**！

### 细节 ②：模糊查询为什么禁止直接手写 `LIKE` 或 `ILIKE`？
- PostgreSQL 的 `LIKE` 区分大小写，忽略大小写得用方言关键字 `ILIKE`；
- MySQL 默认 `utf8mb4_0900_ai_ci` 的 `LIKE` 本身就忽略大小写，写 `ILIKE` 会直接语法报错！

本项目在 `internal/pkg/query` 封装了 **`query.Like(keyword, "username", "nickname")`**，自动识别当前数据库驱动：PG 下拼 `ILIKE`、MySQL 下拼 `LIKE`，并且自动转义用户输入里的 `%` 和 `_` 通配符防止恶意全表扫描。

::: details 概念小课堂：什么是「数据库迁移（Migration）」？
把数据库结构变更当成 Git 提交来管理！每一个版本有两个文件：`.up.sql` 就像“前进档”（建表/加字段），`.down.sql` 就像“倒车档”（删表/还原）。系统会在数据库里建一张记录表 `schema_migrations` 记下“已经执行到第 26 号了”，下次启动自动只跑第 27 号，绝不重复执行。
:::

---

## 延伸阅读与权威参考

- **PostgreSQL 官方中文文档**：[PostgreSQL 16 中文手册](http://www.postgres.cn/docs/16/)
- **MySQL 8.0 官方文档**：[MySQL 8.0 Reference Manual](https://dev.mysql.com/doc/refman/8.0/en/)
- **为什么 `NULL` 会让唯一索引失效**：[PostgreSQL 文档 — Unique Indexes & NULLs](https://www.postgresql.org/docs/current/indexes-unique.html)

数据库能稳稳切换后，下一篇看高并发性能的关键——如何优雅地做缓存且绝不产生脏数据：[2.7 缓存设计与版本化失效架构](/architecture/07-cache-and-consistency)。
