# 7.1 全站小白术语小百科

> **一句话看懂**：阅读架构文档时最怕突然蹦出一个英文缩写卡壳！本页把整套 RBAC 系统里出现的所有高频专业术语，统一用 **「一句话大白话 + 生活类比 + 本项目在哪用 + 权威参考链接」** 整理成字典，遇到不懂的直接 `Ctrl + F` 或用顶部搜索框一秒查懂！

---

## 一、架构与工程基础

| 术语 | 一句话大白话 | 生活类比 | 本项目在哪用 | 权威延伸阅读 |
| :--- | :--- | :--- | :--- | :--- |
| **Contract-First（契约优先）** | 先写死接口文档（合同），前后端再照合同施工 | 盖楼前先签死施工蓝图 | `contracts/openapi.yaml` | [OpenAPI 3.1 规范](https://spec.openapis.org/oas/latest.html) |
| **OpenAPI** | 机器可读的 REST 接口说明书标准（YAML/JSON） | 带条形码的标准菜谱 | 生成 `schema.d.ts` 与后端 6 维校验 | [Swagger OpenAPI 指南](https://swagger.io/docs/specification/v3_0/about/) |
| **Middleware（中间件）** | 在真正业务代码前后按顺序套的一层层通用拦截器 | 机场过安检的 17 道闸机 | `backends/go/internal/middleware/` | [Gin 中间件文档](https://gin-gonic.com/zh-cn/docs/examples/using-middleware/) |
| **ADR（架构决策记录）** | 记录“当初为什么选方案 A 而不选 B”的简短档案 | 家庭买房决策备忘录 | `docs/decisions.md`（D1–D17） | [ADR 指南](https://adr.github.io/) |
| **C4 模型** | 把软件架构按地图缩放分为 4 层的画图方法 | 高德地图的全国→省→市→街道视图 | [2.1 系统总架构](/architecture/01-overview) | [c4model.com](https://c4model.com/) |
| **Feature Flag（功能开关）** | 不用改代码重编译，靠配置就能启停某个大模块 | 家里配电箱的分路空气开关 | `featuresvc` 与 `x-feature` | [Martin Fowler Feature Toggles](https://martinfowler.com/articles/feature-toggles.html) |
| **Fail-Closed（默认拒绝）** | 一旦配置缺失、开关未知或校验异常，宁可拒绝也不放行 | 银行金库断电后自动锁死 | `featuresvc`、`tenant_plugin`、`DataScope` | [OWASP Fail Securely](https://owasp.org/www-community/Fail_securely) |
| **i18n / l10n（国际化）** | 让同一套软件能流畅切换多国语言、时区与日期格式 | 机场的多语种导视牌 | `zh-CN` / `en-US` 双语与 `i18n_key` | [MDN Accept-Language](https://developer.mozilla.org/zh-CN/docs/Web/HTTP/Headers/Accept-Language) |

---

## 二、权限与多租户核心

| 术语 | 一句话大白话 | 生活类比 | 本项目在哪用 | 权威延伸阅读 |
| :--- | :--- | :--- | :--- | :--- |
| **RBAC** | 基于角色的权限控制：人→角色→权限，解耦人员变动 | 公司的岗位职责说明书 | `sys_user` / `sys_role` / `sys_permission` | [NIST RBAC](https://csrc.nist.gov/projects/role-based-access-control) |
| **DataScope（数据权限）** | 决定进同一页面后，能看全公司、本部门还是仅本人数据 | 档案室不同主管能开的抽屉不同 | 5 级 `perm.DataScope` | [4.3 RBAC 与数据权限](/modules/03-rbac-permissions) |
| **Multi-Tenant（多租户）** | 一套程序同时服务多家企业客户且数据完全隔离 | 写字楼把不同楼层租给不同公司 | 26 张租户表 + `tenant_plugin` | [Azure 多租户架构](https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/overview) |
| **Impersonation（租户模拟）** | 平台管理员经审计后临时以某租户管理员视角进后台排查 | 物业工程师拿登记过的万能卡进屋修水电 | `POST /tenant/tenants/:id/impersonate` | [4.5 多租户体系](/modules/05-multi-tenant) |
| **防提权（Privilege Escalation）** | 禁止低权限管理员给自己或别人授出超越自身范围的权限 | 科长不能私自签发任命自己当局长的红头文件 | 角色权限/数据范围子集校验、`GuardTargetUsers` | [OWASP Broken Access Control](https://owasp.org/Top10/A01_2021-Broken_Access_Control/) |

---

## 三、数据库与缓存技术

| 术语 | 一句话大白话 | 生活类比 | 本项目在哪用 | 权威延伸阅读 |
| :--- | :--- | :--- | :--- | :--- |
| **Snowflake（雪花 ID）** | 分布式环境应用层生成的 64 位趋势递增全局唯一主键 | 带时间戳+机器编号的快递单号 | `internal/pkg/idgen`，JSON 转 `string` | [Wikipedia Snowflake ID](https://en.wikipedia.org/wiki/Snowflake_ID) |
| **Soft Delete（软删除）** | 删数据时不真删行，而是标记删除时间戳保留历史轨迹 | 电脑里的回收站 | `deleted_at BIGINT DEFAULT 0` | [2.6 双数据库架构](/architecture/06-dual-database) |
| **Materialized Path（物化路径）** | 把树节点从根到父级的完整路径存成字符串，1 条 SQL 查全子树 | 快递收件地址“省,市,区,街道” | `sys_dept.ancestors` | [3.2 部门树设计](/database/02-er-rbac-org) |
| **Migration（数据库迁移）** | 把建表、改字段写成带编号的 `.up.sql`/`.down.sql` 纳入 Git | 数据库表结构的时光机 | `db/migrations/{postgres,mysql}/` | [2.6 双库迁移](/architecture/06-dual-database) |
| **版本化缓存键** | 把版本号写进缓存 Key，改数据时只把版本号 `+1` 瞬时淘汰旧缓存 | 换掉教学楼大厅的课表总版本号 | `permver`、`cfgver`、`tenantver` | [2.7 缓存架构](/architecture/07-cache-and-consistency) |
| **`SetNX` / `GetDel`** | 缓存的原子“抢锁”与“阅后即焚”命令 | 抢卫生间锁门 / 拆一次性密信 | 定时任务分布式锁、TOTP 防重放、OAuth `state` | [Redis SET 命令文档](https://redis.io/docs/latest/commands/set/) |

---

## 四、安全、认证与加密协议

| 术语 | 一句话大白话 | 生活类比 | 本项目在哪用 | 权威延伸阅读 |
| :--- | :--- | :--- | :--- | :--- |
| **JWT（JSON Web Token）** | 带防伪签名的自包含身份令牌（注意：仅签名，未加密！） | 游乐园入园防伪手环 | Access Token（15 分钟） | [阮一峰 JWT 教程](https://www.ruanyifeng.com/blog/2018/07/json_web_token-tutorial.html) |
| **Token Rotation（令牌轮换）** | 每次刷新令牌后立刻作废旧 Refresh Token 并签发全新的 | 每次兑奖把旧票撕掉换新票 | `POST /auth/refresh` 单飞刷新 | [RFC 9700](https://datatracker.ietf.org/doc/html/rfc9700) |
| **bcrypt** | 故意算得很慢、自带随机盐的单向密码哈希算法 | 把密码绞碎成肉泥再撒一把随机盐 | `sys_user.password_hash` | [OWASP Password Storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html) |
| **MFA / TOTP（RFC 6238）** | 密码之外再加一层每 30 秒变化的 6 位手机动态口令 | 进门既要刷门禁卡又要按指纹 | `features.mfa` / `sys_user_mfa` | [RFC 6238](https://datatracker.ietf.org/doc/html/rfc6238) |
| **OAuth 2.0 / OIDC / PKCE** | 授权第三方身份登录的安全协议，PKCE 防止回调授权码被中途截胡 | 酒店泊车代客钥匙 + 接头暗号 | `features.social` / `sys_user_social` | [阮一峰 OAuth 2.0](https://www.ruanyifeng.com/blog/2019/04/oauth-grant-types.html) |
| **AES-256-GCM** | 现代高强度对称认证加密，既保密又能防密文被篡改 | 带防拆封条的军用密码箱 | 加密 S3/SMTP/短信/MFA 密钥落库 | [Wikipedia AES-GCM](https://zh.wikipedia.org/wiki/%E4%BC%BD%E7%BD%97%E7%93%A6/%E8%AE%A1%E6%95%B0%E5%99%A8%E6%A8%A1%E5%BC%8F) |
| **SSRF（服务端请求伪造）** | 黑客诱骗后端服务器去访问内网敏感地址（如 Redis/云元数据） | 骗物业保安替你去拍财务室电脑屏幕 | `internal/pkg/netguard` 拦截内网出站 | [OWASP SSRF 防护](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html) |
| **防枚举 / 消除侧信道** | 不通过不同报错信息泄露“这个账号或租户到底存不存在” | 门卫对查无此人和密码错说同一句话 | 登录统一 `40103`、越权统一 `40400` | [OWASP Authentication](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html) |

---

## 五、文件、实时通信与可观测性

| 术语 | 一句话大白话 | 生活类比 | 本项目在哪用 | 权威延伸阅读 |
| :--- | :--- | :--- | :--- | :--- |
| **BYOS（自带对象存储）** | SaaS 企业租户接入自己的 S3/OSS 存储桶存文件 | 客户在银行租保险箱自带私家保险柜 | `sys_storage_config`（普通租户限 S3） | [4.7 文件中心 BYOS](/modules/07-file-storage) |
| **Pre-signed URL（预签名链接）** | 后端离线算出的 5 分钟有效临时云存储直链，过期自动失效 | 带有效期和防伪印章的一次性仓库提货单 | S3 文件下载 `GET /files/:id/url` | [AWS S3 Presigned URL](https://docs.aws.amazon.com/AmazonS3/latest/userguide/using-presigned-url.html) |
| **SSE（Server-Sent Events）** | 基于普通 HTTP 的服务器→浏览器单向实时推送流 | 地铁站里的单向广播喇叭 | `/api/v1/message/stream` | [阮一峰 SSE 教程](https://www.ruanyifeng.com/blog/2017/05/server-sent_events.html) |
| **Prometheus** | 定时抓取 `/metrics` 指标做监控大盘和告警的开源系统 | 汽车仪表盘 + 故障报警灯 | `GET /metrics` | [Prometheus Docs](https://prometheus.io/docs/introduction/overview/) |
| **W3C `traceparent`** | 跨服务、跨日志串联同一次用户请求的国际统一链路追踪编号 | 包裹从下单到签收全程不变的物流单号 | `Trace` 中间件与 `sys_api_log.trace_id` | [W3C Trace Context](https://www.w3.org/TR/trace-context/) |

---

想进一步系统深造本基座背后的每一项技术？翻看最后一页精品书单：[7.2 权威参考文章与学习路线书单](/reference/resources)。
