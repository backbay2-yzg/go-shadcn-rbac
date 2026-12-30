# 1.3 文件存储设计

## 1. 数据模型与对象键规范

- `sys_storage_config`（全局表，软删，仅平台管理员管理）：`id, name, driver (local|s3), is_default, config_json (enc:v1:... AES-256-GCM 加密), status, remark, created_at, updated_at, deleted_at`，唯一索引 `(name, deleted_at)`；种子 `id=1` 为默认 `local` 存储（`basePath: "./uploads"`）。
- `sys_file`（租户表，软删，接入 `DataScope(dept_id, created_by)`）：`id, tenant_id, storage_id, driver, object_key, original_name, ext, mime_type, size, sha256, biz_type, dept_id, created_by, created_at, updated_at, deleted_at`。
- 对象键固定为 `t/<tenantId>/<yyyy>/<mm>/<snowflake>.<ext>`，彻底隔离租户路径并避免路径穿越。

## 2. 安全与下载设计

- 上传校验：扩展名白名单（排除 `.exe/.sh/.bat/.cmd/.php/.jsp/.js/.html/.htm` 等可执行/脚本）、大小限制（20MB）、`http.DetectContentType` 嗅探真实 MIME 并校验防伪装、计算 SHA-256。
- 下载策略：
  - `GET /files/{id}/url`（登录即可，按租户+业务类型/数据权限校验）：S3 驱动签发 5 分钟 SigV4 Presigned GET URL；本地驱动签发 5 分钟 Cache 一次性/短时票据 URL `/api/v1/public/files/ticket/{token}`。
  - `GET /files/{id}/download`（`files:file:download`）：本地直接流式响应，S3 返回 302 跳转至预签名 URL。
  - 响应头始终带 `X-Content-Type-Options: nosniff`；SVG / HTML / XML 等风险类型强制 `Content-Disposition: attachment` 与 `Content-Security-Policy: sandbox`。
- 存储配置加密：使用 `security.EncryptAESGCM`（密钥由 `security.encryptionKey` 或回退 `jwt.secret` 派生 SHA-256），接口列表不回显 `secretAccessKey`，仅返回 `hasSecret: true`。
