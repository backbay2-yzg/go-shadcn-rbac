# 2.8 纵深安全防线全景

> **一句话看懂**：安全从来不是靠“加个登录密码”就万事大吉。在软件工程里，专业系统遵循 **纵深防御（Defense in Depth）** 原则——就像中世纪城堡有护城河、城墙、内城门和保险库一样，本基座从网络入口到数据库密文层层设防，即使外层被绕过，内层依然守得住！

---

## 1. 四层纵深安全防御架构图

```mermaid
flowchart TB
    ATTACK["外部流量与潜在威胁"]

    subgraph L1["第一道防线：网络与接入层"]
        A1["TrustedProxies 可信代理校验<br/>防伪造 X-Forwarded-For 绕过限流"]
        A2["CORS 域名白名单 + IP 黑名单 + RPM 限流"]
        A3["Nginx 上传上限 25m + 强制 X-Content-Type-Options: nosniff"]
    end

    subgraph L2["第二道防线：身份认证与防爆破层"]
        B1["防租户枚举: 租户无效与密码错统一返回 40103"]
        B2["bcrypt 慢哈希密码 + 历史密码禁复用 + 定期过期(40303)"]
        B3["登录失败计数锁定(42900) + 图形验证码 / Cloudflare Turnstile"]
        B4["双令牌轮换 + 吊销黑名单 + MFA/TOTP(40304) + OAuth2 PKCE"]
    end

    subgraph L3["第三道防线：多租户隔离与授权防越权层"]
        C1["租户 ID 登录后只信 JWT，绝不信前端传参"]
        C2["GORM tenant_plugin Fail-Closed：禁裸 .Table() 绕过"]
        C3["角色权限子集 + 数据范围子集 + GuardTargetUsers 防提权"]
        C4["5 级 DataScope 保护 List + 单条 load，越权统一回 40400"]
        C5["无 viewSensitive 时手机号/邮箱后端脱敏且忽略回传脱敏值"]
    end

    subgraph L4["第四道防线：数据密文、文件与出站防 SSRF 层"]
        D1["AES-256-GCM 加密落库 (S3/SMTP/短信/MFA 密钥)，永不回显明文"]
        D2["netguard 出站卫士：阻断内网/回环/NAT64/Teredo/6to4 SSRF"]
        D3["流式文件上传真实 MIME 嗅探 + SVG/HTML 强制 attachment + CSP sandbox"]
        D4["审计日志敏感字段与验证码自动脱敏 (******)"]
    end

    ATTACK --> L1 --> L2 --> L3 --> L4
```

---

## 2. 小白必懂的 6 个企业级安全亮点

### 亮点 ①：什么是「防提权（Privilege Escalation）」检查？
假设部门经理只有「查看和编辑用户」的权限，但也有「管理角色」的权限：
- **反例**：如果系统不做防提权检查，部门经理就可以新建一个“超级角色”，把连自己都没有的“删除全公司数据”权限勾上，然后分配给自己，瞬间变成超级管理员！
- **本基座方案**：在编辑角色/授权/分配用户时强制执行三重检查：
  1. **权限子集检查**：你只能把自己拥有的功能权限分给别人；
  2. **数据范围子集检查**：你只有“本部门”视野，就不能给别人造一个“全公司”视野的角色；
  3. **`GuardTargetUsers` 防操控高位用户**：你不能重置密码、停用或修改比你权限更高的管理员账号（例如不能重置 `super_admin`），且管理员不能自重置自己的 MFA。

### 亮点 ②：什么是「防枚举（Anti-Enumeration）」与「消除存在性侧信道」？
- **登录前识别租户**：不管租户编码不存在、已停用还是已过期，接口都统一返回 `{ matched: false }`；登录时租户不存在和密码错误都统一返回 `40103`，黑客无法批量扫描猜出平台上入驻了哪些客户公司。
- **单条资源越权**：当你猜了一个不属于你部门的用户 ID 或文件 ID 调用 `GET /users/999`，系统**不返回 `403 无权限`**（那样反而等于告诉黑客“999 号确实存在！”），而是直接返回 **`40400 资源不存在`**！

### 亮点 ③：什么是「SSRF 防护（`netguard`）」？
当允许用户在后台配置 S3 对象存储地址、OAuth2 地址或短信网关地址时，黑客可能故意填一个 `http://127.0.0.1:6379` 或云厂商元数据内网地址 `http://169.254.169.254`，诱骗服务器帮你去攻击内网机器——这就叫 **SSRF（服务端请求伪造）**。
- 本基座所有出站 HTTP 客户端统一走 `internal/pkg/netguard`，在真正建连（Dial）时校验解析出的真实 IP，默认拦截所有内网、回环、链路本地、NAT64、Teredo、6to4 地址（防范 DNS Rebinding 绕过）。

### 亮点 ④：为什么敏感密钥要用 AES-256-GCM 密文落库？
对象存储（S3）的 `secretAccessKey`、邮件/短信通道密钥、用户 MFA TOTP 密钥**必须**在运行时解密使用（不能用单向哈希），但直接明文存数据库一旦拖库全军覆没。
- 系统使用现代认证加密算法 **AES-256-GCM**（密文前缀 `enc:v1:`），支持独立配置 `security.encryptionKey`（避免轮换 `jwt.secret` 导致历史密文无法解密），且接口层永远只返回 `hasSecret: true`，更新时留空即保留原密钥。

### 亮点 ⑤：文件上传防木马与防 XSS（跨站脚本）
- 不仅查文件后缀名，还会流式读取真实文件头进行 **`http.DetectContentType` MIME 嗅探**，拦截把 HTML/可执行脚本改后缀伪装成 `.jpg` 或 `.pdf` 的攻击；
- 下载响应一律带 `X-Content-Type-Options: nosniff`；SVG / HTML / XML 等可能嵌脚本的格式强制 `Content-Disposition: attachment` 和 `Content-Security-Policy: sandbox`，绝不在同域浏览器里直接执行恶意脚本！

### 亮点 ⑥：开发态 Codegen Studio 的本地防劫持防线
代码生成器能在开发机上读写源码文件，威力巨大。所以开发中间件强制验证：
- 仅 `app.env=dev` 生效且绝不进入生产构建；
- 校验 `loopback` 来源 IP + `Host` 白名单防 DNS Rebinding + `Sec-Fetch-Site` 拒绝跨站请求 + `Origin` + 随机 32 字节 CSRF Token；
- 写入路径严格白名单校验防路径穿越（`../`）。

::: details 概念小课堂：什么是「敏感字段脱敏（Data Masking）」？
普通客服看用户列表时，需要知道有这个人，但不需要看到完整手机号和邮箱。没有 `system:user:viewSensitive` 权限时，后端直接返回 `138****5678` 和 `zh***@example.com`；更贴心的是，如果该员工把用户资料打开编辑了姓名再点保存，前端原样回传了 `138****5678`，后端会自动识别并忽略这个脱敏值，不会把真实手机号覆盖毁掉！
:::

---

## 延伸阅读与权威参考

- **Web 安全最高权威榜单**：[OWASP Top 10（中文翻译版）](https://owasp.org/www-project-top-ten/)
- **SSRF 服务端请求伪造详解**：[OWASP — Server Side Request Forgery Prevention Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html)
- **AES-GCM 认证加密原理**：[Wikipedia — Galois/Counter Mode (GCM)](https://zh.wikipedia.org/wiki/%E4%BC%BD%E7%BD%97%E7%93%A6/%E8%AE%A1%E6%95%B0%E5%99%A8%E6%A8%A1%E5%BC%8F)
- **bcrypt 密码哈希原理**：[OWASP — Password Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)

至此，整个系统的骨架与神经已经全部摸透！下一章我们潜入最硬核的数据层，用 **6 张清晰的分域 ER 图**彻底讲透全部 **33 张数据库表**：[3.1 数据库设计哲学与 33 张表全景](/database/01-design-philosophy)。
