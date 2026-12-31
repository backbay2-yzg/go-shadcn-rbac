# 2.7 缓存设计与版本化失效架构

> **一句话看懂**：后台系统每次请求都要查“这个用户有什么权限、当前系统参数是什么”，如果每次都查数据库，数据库很快就会被压垮。但加了缓存后，**最难的问题是“管理员改了角色权限后，怎么让 1 万个用户的旧缓存瞬间失效？”** 本基座用极其优雅的 **「版本号自增缓存键」** 做到 **O(1) 瞬时失效**，绝不扫描删除！

---

## 1. 内存缓存 vs Redis：一套接口无缝切换

在 `internal/infra/cache/` 中，系统定义了极简的统一缓存接口（`Get / Set / Del / SetNX / Incr / GetDel`）：
- **本地开发或单机部署**：`config.yaml` 中 `redis.addr: ""` 留空 → 自动启用**进程内内存缓存**，零外部依赖开箱即用；
- **多实例集群部署**：填入 `redis.addr: "redis:6379"` → 自动切换为 **Redis**，所有键统一加上 `rbac:` 前缀，多台后端共享会话吊销、权限缓存和定时任务分布式锁。

---

## 2. 什么是「版本号自增缓存键」？（小白秒懂类比）

想象你是学校教务处，全校 5000 名学生手里都拿着一张“课程表缓存”。现在学校改了全校课表，传统笨办法是挨个敲 5000 个宿舍门回收旧课表（对应 Redis 里危险的 `KEYS *` 扫描删除，会把线上 Redis 直接卡死！）。

**本基座的聪明做法（版本化缓存键）**：
在教学楼大厅挂一块**大电子屏**，上面只写一个数字：`当前全局版本 = 1`。
- 学生领课表时，在封面写上编号 `课表_版本1_张三`；
- 学校一改课表，教务处**不需要去找任何学生**，只需把大厅电子屏的数字 `+1` 改成 **`2`**！
- 下一秒任何学生来查，拼出来的编号变成 `课表_版本2_张三` → 没命中缓存 → 自动从数据库算最新课表存入新键；旧的 `版本1` 缓存过 30 分钟（TTL）自己自然过期消失！

```mermaid
flowchart LR
    ADMIN["管理员修改角色权限"] -->|"1. 仅执行 1 次原子 +1 (O(1) 耗时!)"| VER["电子屏版本号<br/>permver:100 从 5 -> 6"]
    USER["租户 100 的任意用户发起请求"] -->|"2. 先读版本号"| VER
    VER -->|"拼出新 Key:<br/>perm:100:g2:6:uid"| LOOKUP{"缓存命中?"}
    LOOKUP -->|"新版本未命中"| DB["3. 查库重算最新权限快照<br/>写入新 Key (TTL 30m)"]
    LOOKUP -->|"命中"| FAST["毫秒级直接返回"]
    OLD["旧 Key (perm:100:g2:5:uid)"] -.->|"无需删除，静待 TTL 自动过期"| EXPIRE["自动回收"]
```

---

## 3. 全站缓存键与精确失效矩阵

系统里有 3 组采用版本化策略的高频热点数据，加上会话、安全、锁等专用缓存键，全部一览如下：

### 3.1 版本化缓存矩阵

| 业务域 | 版本号键（永不过期，只增不减） | 数据缓存键格式 & TTL | 什么操作触发版本号自增？ |
| :--- | :--- | :--- | :--- |
| **用户权限快照** | `permver:global`（全局）<br/>`permver:<tid>`（单租户） | `perm:<tid>:<gver>:<tver>:<uid>`<br/>（TTL **30 分钟**） | • 改当前租户角色/权限/数据范围/用户角色/部门树 → `Perm.BumpCurrent(ctx)`<br/>• 改单租户套餐 → `Perm.BumpTenant(ctx, tid)`<br/>• 改套餐权限或停用套餐 → `Perm.BumpPackage(ctx, pkgID)`<br/>• 改全局 `sys_permission` → `Perm.BumpAll(ctx)` |
| **运行时动态参数** | `cfgver:global`（全局）<br/>`cfgver:<tid>`（单租户） | 单键 `cfg:<gver>:<tver>:<tid>:<key>`（10m）<br/>公开集 `cfgpub:<gver>:<tver>:<tid>`（5m） | • 平台改全局 `sys_config` → `Configs.BumpGlobal(ctx)`<br/>• 租户改/删 `sys_tenant_config` → `Configs.BumpTenant(ctx, tid)` |
| **租户信息解析** | `tenantver:code` | `tenant:<tid>`（60s） | • 新建/修改/停用/删除 `sys_tenant` → `Tenants.Invalidate(ctx, tid)` |

### 3.2 会话、安全防护与分布式锁专用键

| 缓存键格式 | 用途 | 关键安全设计 |
| :--- | :--- | :--- |
| `sess:revoked:<sid>` | **JWT 即时吊销黑名单**（TTL = `accessTtl + 1m`） | 解决 JWT 签发后原本无法提前作废的痛点；强踢/改密/停用立刻写入，下一次请求马上报 `40102` |
| `sess:active:<sid>` | **在线活跃度节流阀**（TTL 1 分钟） | 防止同一用户 1 秒发 20 个请求就写 20 次数据库更新 `last_active_at` |
| `login:fail:<tid>:<username>` | 登录密码失败计数 | 达到 `loginMaxFailures`（默认 5）触发锁定 `42900` |
| `mfa:user:fail:<tid>:<uid>` | MFA 验证失败计数（按用户限流） | 防止反复重登刷挑战 Token 爆破 6 位 TOTP |
| `mfa:login:<sha256(token)>` | MFA 登录挑战临时凭证 | 键存 **SHA-256 哈希**，即便查看缓存监控也不会泄露原始令牌 |
| `mfa:step:<tid>:<uid>:<step>` | TOTP 时间步原子防重放（`SetNX`） | 同一个 6 位动态码 30 秒内只能用一次 |
| `oauth:state:<sha256(state)>` | OAuth2 一次性防 CSRF 状态（`GetDel`） | 原子读取并删除，彻底防止并发重放攻击 |
| `job:lock:<id>:<minute>` / `job:running:<id>` | 定时任务多机调度锁与防重叠互斥锁 | 多副本部署同一分钟只执行一次，且定时触发与手动执行互斥 |

::: details 概念小课堂：什么是 Redis 的 `SetNX` 和 `GetDel`？
- **`SetNX`（Set if Not Exists）**：就像上厕所抢坑锁门——“如果没被占，我就占上并锁门（返回成功）；如果已经被别人占了，直接告诉我失败”。因为是原子操作，天生适合做**分布式锁**和**防重放**！
- **`GetDel`**：在一个原子动作里“读出值并立刻销毁”（阅后即焚），确保像 OAuth 回调 `state` 或文件下载票据即使被黑客同时并发打 100 个请求，也只有第 1 个能成功！
:::

---

## 延伸阅读与权威参考

- **Redis 官方文档**：[Redis Documentation](https://redis.io/docs/latest/)
- **为什么生产严禁使用 `KEYS *`**：[Redis `KEYS` 命令警告说明](https://redis.io/docs/latest/commands/keys/)
- **缓存失效经典策略**：[Martin Fowler — Two Hard Things (Cache Invalidation)](https://martinfowler.com/bliki/TwoHardThings.html)

性能和一致性稳了之后，最后看架构篇压轴大戏——整套系统是如何构筑四层纵深安全防线的：[2.8 纵深安全防线全景](/architecture/08-security-architecture)。
