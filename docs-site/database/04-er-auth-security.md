# 3.4 安全认证与会话域（4 张表 ER 图）

> **一句话看懂**：这 4 张表全都是 `sys_user` 的“贴身安全保镖”（全部带 `tenant_id`）——分别负责管理 **当前在线登录会话**、**防止重复使用旧密码**、**手机动态口令 MFA**、以及 **GitHub / OIDC 三方登录绑定**。

---

## 1. 4 张表 ER 实体关系图

```mermaid
erDiagram
    sys_user {
        bigint id PK "用户ID"
        bigint tenant_id "租户ID"
        varchar username "登录账号"
        varchar password_hash "当前bcrypt密码"
        timestamptz pwd_changed_at "最后改密时间"
        boolean must_change_pwd "强制改密标记"
    }

    sys_user_session {
        bigint id PK "会话ID (写入JWT sid)"
        bigint tenant_id "租户ID"
        bigint user_id FK "所属用户ID"
        varchar username "用户名快照"
        varchar refresh_token_hash UK "RefreshToken的SHA-256摘要"
        varchar ip "登录IP"
        varchar user_agent "浏览器/设备UA"
        boolean impersonated "是否平台管理员模拟视角会话"
        timestamptz expires_at "会话过期时间"
        timestamptz revoked_at "吊销时间 (NULL=有效)"
        timestamptz last_active_at "最近活跃时间(1m节流)"
        timestamptz created_at "登录时间"
    }

    sys_user_password_history {
        bigint id PK "雪花主键"
        bigint tenant_id "租户ID"
        bigint user_id FK "所属用户ID"
        varchar password_hash "历史bcrypt哈希"
        timestamptz created_at "设置时间"
    }

    sys_user_mfa {
        bigint user_id PK,FK "用户ID (1对1主键)"
        bigint tenant_id "租户ID"
        text secret_enc "AES-256-GCM密文TOTP密钥"
        text recovery_codes_json "AES-256-GCM密文恢复码哈希集"
        boolean enabled "是否已启用MFA"
        timestamptz created_at "创建时间"
        timestamptz updated_at "更新时间"
    }

    sys_user_social {
        bigint id PK "雪花主键"
        bigint tenant_id UK "租户ID"
        bigint user_id FK "绑定的本系统用户ID"
        varchar provider UK "三方提供商 如 github / oidc"
        varchar open_id UK "三方唯一用户ID"
        varchar union_id "跨应用联合ID"
        varchar nickname "三方昵称"
        varchar email "三方邮箱"
        varchar avatar "净化后的https头像URL"
    }

    sys_user ||--o{ sys_user_session : "一个用户可多端同时在线"
    sys_user ||--o{ sys_user_password_history : "记录最近N次旧密码"
    sys_user ||--o| sys_user_mfa : "1对1 MFA绑定配置"
    sys_user ||--o{ sys_user_social : "可绑定多个三方账号"
```

---

## 2. 4 张表的安全设计精髓

| 表名 | 所属开关 | 为什么这样设计？（安全亮点） |
| :--- | :---: | :--- |
| **`sys_user_session`** | 核心表 | • **不存明文 Refresh Token**，只存 `SHA-256` 哈希（`uk_session_refresh`），即使数据库泄露攻击者也无法直接换取新令牌；<br/>• **`impersonated` 持久化标记**：平台管理员模拟租户登录时记为 `true`，即便 15 分钟后令牌刷新也能透传至新 JWT，既对管理员豁免租户强制改密/强制 MFA（防锁死），又禁止管理员在模拟态篡改对方 MFA！ |
| **`sys_user_password_history`** | 核心表 | • 配合租户参数 `security.password.historyCount`（如 `3`），改密时逐条 `bcrypt.CompareHashAndPassword` 校验最近 3 次密码，防止员工“改个密码又改回老密码”糊弄安全策略；索引 `(tenant_id, user_id, created_at)` 加速按时间查询 |
| **`sys_user_mfa`** | `mfa` | • 与 `sys_user` 严格 **1:1**（直接拿 `user_id` 做主键）；<br/>• `secret_enc` 和 `recovery_codes_json` 全经 **AES-256-GCM 加密**，且 GORM 模型标记 `json:"-"`，绝不会意外序列化到接口响应里 |
| **`sys_user_social`** | `social` | • 唯一约束 `(tenant_id, provider, open_id)` 保证同一个三方账号在同一租户内只能绑定一个用户；<br/>• 写入 `avatar` 前强制 URL 净化，只放行合法 `http`/`https`，拦截 `javascript:` XSS 注入 |

::: details 概念小课堂：为什么密码用 `bcrypt`，而 Refresh Token 用 `SHA-256`？
- **用户密码**通常较短（8–16 位）且容易被字典猜，所以要用**故意算得很慢**的 `bcrypt`（自带随机盐 Salt），让黑客每秒只能试几次；
- **Refresh Token** 是系统随机生成的 256 位超长高熵字符串，全宇宙算力都猜不到，直接用极快的 `SHA-256` 算摘要存入数据库当唯一索引查即可，既安全又零性能损耗！
:::

---

## 延伸阅读与权威参考

- **TOTP 动态口令标准**：[IETF RFC 6238 — TOTP: Time-Based One-Time Password Algorithm](https://datatracker.ietf.org/doc/html/rfc6238)
- **哈希与加密区别**：[OWASP — Cryptographic Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html)

接着看第四张 ER 图——支撑动态配置、多租户字典与 BYOS 云存储的 [3.5 参数、字典与文件存储域（6 张表）](/database/05-er-system-file)。
