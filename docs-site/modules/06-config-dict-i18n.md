# 4.6 动态参数、租户化字典与国际化（i18n）

> **一句话看懂**：写死在代码里的配置改一次就要重新编译发版，太笨重！本篇的三大基础能力帮你把 **运行时参数**、**下拉选项字典**、**中英双语与时区** 全部动态化、租户化，且做到“平台管默认、租户按需改、不改自动兜底”。

- **所属契约 Tag**：`config`、`dict` + 全局 `i18n` 基础设施

---

## 1. 运行时动态参数（`config`）

### 三层读取优先级决策图

```mermaid
flowchart TD
    READ["业务代码调用 configsvc.GetString/Int/Bool(ctx, key)"] --> Q1{"是否普通租户 且<br/>sys_config.overridable == true?"}
    Q1 -->|"是"| Q2{"sys_tenant_config 中存在<br/>本租户的覆盖值?"}
    Q2 -->|"存在"| V1["返回租户覆盖值<br/>(版本缓存 cfg:<gver>:<tver>:<tid>:<key>)"]
    Q2 -->|"不存在"| Q3{"sys_config 全局值存在?"}
    Q1 -->|"否 (平台或不可覆盖)"| Q3
    Q3 -->|"存在"| V2["返回平台全局默认值"]
    Q3 -->|"不存在"| V3["返回代码内置 fallback 默认值"]
```

### 基座内置 15 项系统参数速查表

| 参数 Key | 类型 | 允许租户覆盖 | 登录前公开 | 作用与默认值 |
| :--- | :---: | :---: | :---: | :--- |
| `sys.app.name` | `string` | 是 | | 站点名称（支持每租户独立品牌名） |
| `sys.app.logo` | `string` | 是 | | 站点 Logo URL（每租户品牌） |
| `sys.login.subtitle` | `string` | 是 | | 登录页副标题（每租户品牌） |
| `security.captcha.mode` | `string` | 是 | | 验证码触发模式：`off`(默认) / `afterFailures` / `always` |
| `security.captcha.afterFailures` | `int` | 是 | 否 | 连续失败几次出验证码（默认 `2`） |
| `security.password.minLength` | `int` | 是 | | 密码最小长度 |
| `security.password.requireComplexity` | `bool` | 是 | | 是否要求大小写+数字+特殊字符 |
| `security.password.maxAgeDays` | `int` | 是 | 否 | 密码最长有效期天数（`0` 表示永不过期） |
| `security.password.historyCount` | `int` | 是 | 否 | 禁止复用最近 N 次历史密码 |
| `security.register.enabled` | `bool` | 是 | | 是否开放自助注册（默认 `false`，还需 `features.notify=true`） |
| `security.session.maxConcurrent` | `int` | 是 | 否 | 同账号最大并发在线设备数（`0` 不限） |
| `security.ip.blacklist` | `string` | 否（仅平台） | 否 | IP / CIDR 黑名单 |
| `security.ratelimit.rpm` | `int` | 否（仅平台） | 否 | 全局限流每分钟请求数（RPM） |
| `audit.log.retentionDays` | `int` | 否（仅平台） | 否 | 定时任务清理日志保留天数（默认 `90`） |
| `audit.apiLog.enabled` | `bool` | 是 | 否 | 是否开启全量 API 访问日志 `sys_api_log`（默认 `false`） |

::: warning 严禁把密钥放进动态参数表！
S3 SecretKey、SMTP 密码、短信密钥等敏感信息严禁写入 `sys_config`，必须走各自的加密配置表（AES-256-GCM 密文存储）。
:::

---

## 2. 租户化数据字典（`dict`）

字典就像系统的“标准化下拉选项库”（如性别男/女/未知、状态启用/停用、客户等级 VIP/普通）。在多租户下，A 公司可能想把“客户等级”改成“黄金/铂金”，但又不能改坏 B 公司的数据！

### 整字典原子克隆覆盖 + 平台兜底流程图

```mermaid
flowchart TD
    Q["前端调用 GET /api/v1/system/dicts/{typeCode}<br/>(useDict Hook 按 ['dict', tenantId, typeCode] 缓存)"] --> C1{"当前租户在 sys_dict_type<br/>是否存在该 typeCode?"}
    C1 -->|"存在 (租户自建或已覆盖)"| C2{"该租户字典是否启用 (status=1)?"}
    C2 -->|"启用"| R1["返回本租户启用字典项"]
    C2 -->|"停用"| R2["返回空数组 [] (完全由当前租户接管，不静默回退)"]
    C1 -->|"不存在 且 非平台租户"| C3["回退查询平台租户 1 的启用字典"]
    C3 --> R3["返回平台默认字典项 (管理端标为 inherited=true 只读)"]
```

- **系统内置保护**：4 个基座核心字典（`sys_common_status`、`sys_user_gender`、`sys_data_scope`、`sys_login_status`）标记 `builtin = true, overridable = false`，不可删、不可改编码、不可覆盖。
- **一键原子覆盖（`POST /system/dict-types/{id}/override`）**：对于平台标记 `overridable = true` 的业务字典，普通租户点一次“覆盖”，后端在**单事务内整组克隆 `DictType + 全部启用 DictData`** 到本租户，避免先建空类型导致线上前端下拉框空白！删掉覆盖字典后自动恢复继承平台默认字典。

---

## 3. 中英双语国际化与时区（`i18n`）

项目从阶段零就内置了 **`zh-CN`（简体中文）** 与 **`en-US`（美式英语）** 完整双语基础设施：

```mermaid
flowchart LR
    subgraph FE["前端语言决策优先级"]
        F1["1. 登录后同步 user.locale"] --> F2["2. localStorage('rbac.locale')"] --> F3["3. 浏览器 navigator.language"] --> F4["4. 兜底 zh-CN"]
    end
    FE -->|"请求头携带<br/>Accept-Language: en-US"| BE["后端 middleware.Locale()<br/>解析权重 q 与前缀回退<br/>响应回传 Content-Language"]
    BE --> VAL["参数校验 40000 & 业务错误消息<br/>自动返回对应语言!"]
```

- **动态元数据翻译不硬编码**：菜单表 `sys_permission.i18n_key`（如 `menu.system.users`）和字典项 `sys_dict_data.i18n_key`（如 `dict.sys_user_gender.1`）由前端 `translateMenu` / `translateDict` 优先查双语词典，找不到时无缝回退数据库里的 `title` / `label`（新加自定义业务菜单就算忘了配英文也不报错！）。
- **用户级时区格式化**：`sys_user.timezone`（如 `Asia/Shanghai`、`America/New_York`）配合 `web/src/lib/format.ts` 的 `Intl.DateTimeFormat`，将后端传来的统一 UTC 时间自动转换成用户本地时间展示。
- **国际电话校验**：Go 端 `validate` 的 `phone` 标签兼容国际 E.164 格式（6–20 位数字），绝不写死中国大陆 11 位号段。

::: details 概念小课堂：什么是 `i18n` 和 `Accept-Language`？
- **`i18n`**：英文 **i**nternationalizatio**n** 首尾字母 `i` 和 `n` 中间正好夹着 **18** 个字母，程序员懒得打全称就简写成 `i18n`（同理还有 `k8s`、`l10n`）。
- **`Accept-Language`**：HTTP 标准请求头（如 `Accept-Language: en-US,en;q=0.9,zh-CN;q=0.8`），用来告诉后端“我这个用户优先想看英文，实在没有再给我中文”。
:::

---

## 延伸阅读与权威参考

- **HTTP 内容协商与 `Accept-Language`**：[MDN — Accept-Language（中文）](https://developer.mozilla.org/zh-CN/docs/Web/HTTP/Headers/Accept-Language)
- **浏览器原生国际化 API**：[MDN — `Intl.DateTimeFormat`（中文）](https://developer.mozilla.org/zh-CN/docs/Web/JavaScript/Reference/Global_Objects/Intl/DateTimeFormat)
- **i18next 前端框架文档**：[react-i18next Official Docs](https://react.i18next.com/)

下一篇我们看如何做到“本地磁盘 + AWS S3 / 阿里云 OSS / MinIO + 大客户自带存储桶”全打通：[4.7 文件中心与租户化 BYOS 存储](/modules/07-file-storage)。
