# 4.7 文件中心与租户化 BYOS 存储

> **一句话看懂**：文件管理不仅支持零依赖的**本地磁盘存储**和纯 Go 零三方 SDK 依赖的 **S3 协议云存储（兼容 AWS S3、MinIO、阿里云 OSS、腾讯云 COS、华为云 OBS、Cloudflare R2）**，还支持企业级 **BYOS（自带对象存储）**——VIP 租户可以填自己的 S3 存储桶与目录前缀 `keyPrefix`，且切换存储桶后**老文件依然无缝可下载**！

- **所属契约 Tag**：`file`
- **权限号段**：`4100..4103` 文件管理（默认授权标准套餐）；`4200..4203` 存储配置（**企业选配**，默认不加入标准套餐 `1`，由平台按需勾选授权）

---

## 1. 统一驱动抽象与「双源历史读取」架构图

为什么很多系统在租户更换存储桶后，之前上传的头像和附件全打不开了？本基座用 **「上传固化 `storage_id` + `object_key`、下载走双源解析」** 彻底解决：

```mermaid
flowchart TB
    subgraph UPLOAD["上传阶段: defaultDriver(ctx)"]
        U1["1. 检查本租户有无 is_default=true 且启用存储"]
        U1 -->|"有 (BYOS 自有 S3)"| D_TEN["命中本租户 S3 驱动<br/>固化 keyPrefix/t/<tid>/<yyyy>/<mm>/<id>.<ext>"]
        U1 -->|"无"| D_PLAT["回退命中平台租户 1 默认存储<br/>固化 t/<tid>/<yyyy>/<mm>/<id>.<ext>"]
        D_TEN --> SAVE["写入 sys_file 元数据<br/>(记录 storage_id + 固化 object_key + SHA256 + dept_id + created_by)"]
        D_PLAT --> SAVE
    end

    subgraph DOWNLOAD["下载 / 获取链接阶段: driverByID(ctx, file.StorageID)"]
        R1["按 file.StorageID 查找存储配置:<br/>先查当前租户 -> 再查平台租户 1<br/>(严禁跨租户读取其他租户存储!)"]
        R1 -->|"驱动为 local"| LOC["签发 5 分钟一次性哈希票据 URL<br/>/api/v1/public/files/ticket/:token"]
        R1 -->|"驱动为 s3"| S3["纯 Go AWS SigV4 生成<br/>5 分钟 S3 预签名下载 URL (302 直连云端不占后端带宽!)"]
    end
```

---

## 2. 完整上传校验链与下载鉴权时序图

### 上传 5 道安全关卡
1. **扩展名白名单** + **大小限制（20 MiB，Nginx 层限 25 MiB）**；
2. **流式写入临时文件**（不把 20MB 整块读进内存防 OOM），同时边写边算 **SHA-256 哈希**；
3. **`http.DetectContentType` 真实 MIME 嗅探**：哪怕把恶意 `.html` 或 `.exe` 改名叫 `photo.png`，真实文件头嗅探直接拦截；
4. **`bizType = "avatar"` 严格限定光栅图片**（仅放行 JPG / PNG / GIF / WebP）；
5. **S3 端点出站 `netguard` 校验**（防 SSRF），**本地驱动强制 `filepath.Rel` 越界检查**（防 `../../etc/passwd` 路径穿越）。

### 私有文件安全下载时序图（为什么绝不直接暴露静态文件目录？）

```mermaid
sequenceDiagram
    actor U as 用户浏览器
    participant API as 后端 File Service (loadForRead)
    participant CACHE as Cache / S3
    participant STORE as 磁盘 / 云端对象存储

    U->>API: GET /api/v1/files/{id}/url (仅需登录)
    Note over API: 4 选 1 精细授权校验 (任一满足即放行，否则统一返回 40400):<br/>① biz_type == 'avatar' (本租户头像)<br/>② file.created_by == 当前用户 (上传者本人)<br/>③ 具备 files:file:download 且命中 DataScope<br/>④ 被本租户已发布公告 (status=1) 精确引用的附件
    alt 本地驱动 (local)
        API->>CACHE: 生成随机 token，缓存 key = SHA256(token) (TTL 5m)
        API-->>U: 返回 /api/v1/public/files/ticket/{token}
        U->>API: 浏览器访问票据链接下载 (校验租户活跃状态)
        API->>STORE: 流式读取本地文件返回<br/>(加 X-Content-Type-Options: nosniff；SVG/HTML 强制 attachment + CSP sandbox)
    else S3 云驱动 (s3)
        API->>API: 使用 AES-GCM 解密 SecretKey -> 计算 AWS SigV4 5 分钟预签名 URL
        API-->>U: 返回带签名的 S3 直链 (下载大文件直走 CDN/对象存储，零后端流量压力!)
        U->>STORE: 直接高速拉取对象
    end
```

---

## 3. 多租户 BYOS 安全边界速查

- **驱动白名单**：普通租户**只能新建 `driver = "s3"`**，绝不允许普通租户配置 `local` 本地路径；
- **平台兜底零泄露**：普通租户未配自有存储时，`GET /api/v1/storages` 返回一条 `inherited: true` 的只读平台兜底项，并**强制清零** `basePath`/`endpoint`/`region`/`bucket`/`keyPrefix`/`accessKeyId`/`hasSecret`，绝不暴露平台存储目录或任何凭证；
- **回退保护**：普通租户把自有存储取消默认后，新上传自动平滑回退到平台存储，旧存储保留供老文件读取；已有 `sys_file` 引用的存储配置禁止篡改 `driver`/`endpoint`/`bucket`（允许修改 `keyPrefix`，且只作用于新上传文件）。

::: details 概念小课堂：什么是「预签名 URL（Pre-signed URL）」？
对象存储桶默认是**完全私有**的（外面谁也打不开）。当后端验证完你有权下载这份合同 PDF 后，后端用只有自己知道的 S3 密钥在本地算出一串**带过期时间（5 分钟）和数字签名的临时网址**发给浏览器。浏览器直接拿着这个临时网址去云厂商高速下载，5 分钟一过网址自动作废——既绝对安全，又不经过你的 Go 服务器中转，省下 99% 的服务器带宽费！
:::

---

## 延伸阅读与权威参考

- **AWS SigV4 签名算法官方说明**：[AWS Signature Version 4 Signing Process](https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_sigv4.html)
- **文件上传安全完整指南**：[OWASP — File Upload Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html)

下一篇我们看如何让系统“活”起来——实时推送的公告与站内信中心：[4.8 通知公告、站内信与 SSE 实时推送](/modules/08-notice-message-sse)。
