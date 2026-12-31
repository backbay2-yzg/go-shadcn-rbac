# 文件存储活规格（File Storage Specification）

本规格描述基座文件中心（`sys_file` 与 `sys_storage_config`）的统一存储抽象、多租户 BYOS（自带对象存储）机制、安全边界、接口契约与多语言前端规范（对应决策 D15）。

## 1. 数据表、多租户边界与权限号段

- `sys_storage_config`（**租户表**，`tenant_id`，软删，唯一索引 `(tenant_id, name, deleted_at)`）：保存存储驱动配置（`local` / `s3`），敏感配置 JSON（含可选 S3 `keyPrefix`）通过 AES-256-GCM（`enc:v1:` 前缀，密钥来自 `security.encryptionKey` 或回退 `jwt.secret`）加密落库；种子 `id = 1` 为平台租户 `1` 的默认本地存储。
  - **普通租户驱动白名单**：普通租户**仅允许配置 `driver = "s3"`**（兼容 AWS S3 / MinIO / OSS / COS / OBS / R2），严禁普通租户配置 `local` 本地磁盘路径。
  - **平台兜底与脱敏**：普通租户无自有启用默认存储时，`GET /api/v1/storages` 返回一条 `inherited: true` 的只读平台兜底项，并**强制清零** `basePath`/`endpoint`/`region`/`bucket`/`keyPrefix`/`accessKeyId`/`hasSecret`，绝不暴露平台存储目录或凭证。
  - **回退与引用保护**：平台租户必须保留至少一个默认存储且删除前跨租户检查 `sys_file` 引用；普通租户允许将自有存储的 `isDefault` 置为 `false`（新上传自动回退平台存储，旧存储保留用于历史文件下载），并在本租户无 `sys_file` 引用时可直接删除自有默认存储。
- `sys_file`（租户表，软删，接入 `perm.DataScope(ctx, "sys_file.dept_id", "sys_file.created_by")`）：记录文件元数据、SHA-256、业务分类（`general` / `avatar` / `notice`）与对象键。对象键格式为 `t/<tenantId>/<yyyy>/<mm>/<snowflake>.<ext>`；若命中 S3 存储配置且设置了 `keyPrefix`（经 `storage.NormalizeKeyPrefix` 校验无 `..`/反斜杠/控制字符），则在**上传时固化为** `<keyPrefix>/t/<tenantId>/<yyyy>/<mm>/<snowflake>.<ext>`，后续修改 `keyPrefix` 不影响已上传历史文件的下载。
- **双源驱动解析**：
  - `defaultDriver(ctx)`（上传）：普通租户优先使用本租户 `is_default = true AND status = 1` 存储，否则回退平台租户 `1` 默认存储。
  - `driverByID(ctx, storageID)`（下载、预签名 URL、短时票据 `OpenByTicket`、删除对象）：按 `当前租户 -> 平台租户 1` 双源解析（严禁跨租户访问其他租户的存储配置），确保租户切换自有存储前上传至平台存储的历史文件持续可读。
- **权限 ID**：
  - `4000` 目录（文件中心）、`4100..4103` 文件管理（`platform_only = FALSE`，已授权标准套餐 `package_id = 1`）；
  - `4200..4203` 存储配置（`platform_only = FALSE`，**默认不写入标准套餐 `package_id = 1`**，由平台按需授予企业版 BYOS 套餐）。

## 2. 驱动抽象与安全护栏

- `internal/pkg/storage.Driver`：
  - `LocalDriver`：默认零依赖实现，强制路径规范化与 `filepath.Rel` 越界检查，防路径穿越；支持 `APP_STORAGE_LOCAL_DIR` 覆盖默认根目录。
  - `S3Driver`：零第三方依赖纯 Go AWS SigV4 实现，兼容 AWS S3、MinIO、Cloudflare R2、Aliyun OSS、Tencent COS、Huawei OBS，支持 `forcePathStyle`、可选 `keyPrefix` 与 5 分钟 Query-String 预签名下载链接，所有端点经 `netguard` 校验防 SSRF。
- 上传校验：扩展名白名单、大小限制（20 MiB）、流式临时文件写入并边写边算 SHA-256、`http.DetectContentType` 真实 MIME 嗅探防伪装（拦截 HTML / 可执行文件伪装为图片或 PDF）；`bizType` 按 UTF-8 安全截断（64 字符），且 `bizType = "avatar"` 仅允许光栅图片（JPG/PNG/GIF/WebP）。
- 下载安全：
  - `GET /api/v1/files/:id/url`（登录即可，仅对「头像 `biz_type = avatar`」「上传者本人」「具备 `files:file:download` 且命中 `DataScope`」「被已发布公告 `status = 1` 精确引用的附件（草稿不可见）」放行；未授权统一返回 `40400` 消除存在性侧信道）：S3 返回预签名 URL，本地返回 5 分钟短时缓存票据 URL `/api/v1/public/files/ticket/:token`（缓存键存储 `SHA-256(token)`，兑现时校验所属租户活跃状态）。
  - `GET /api/v1/files/:id/download`（`files:file:download`）：S3 返回 `302 Found`，本地直接流式响应。
  - 始终设置 `X-Content-Type-Options: nosniff`；SVG / HTML / XML 强制 `Content-Disposition: attachment` 与 `Content-Security-Policy: sandbox`。
- 存储配置安全：`/api/v1/storages*` 严禁回显 `secretAccessKey`（仅返回 `hasSecret: boolean`），更新时留空保持原密钥不变；当该存储配置下已存在 `sys_file` 引用时，禁止修改 `driver`、`basePath`、`endpoint` 或 `bucket`（允许修改 `keyPrefix`，仅作用于新上传文件，不影响历史文件下载）。

## 3. 回归测试覆盖

- 驱动单测：`backends/go/internal/pkg/storage/storage_test.go`（含 `TestNormalizeKeyPrefix`）
- 集成测试：`backends/go/test/integration/api_test.go`（`TestFileStorage`）、`backends/go/test/integration/dict_storage_tenant_test.go`（`TestStorageMultiTenantBYOSAndKeyPrefix`）
