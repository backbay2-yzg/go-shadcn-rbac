# 1.3 文件存储（`sys-file`）提案

- **Tier**: L
- **Status**: Archived
- **Created**: 2026-12-30
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.1 1.3) & `docs/decisions.md` (D15)

## 目标

交付统一对象存储抽象（本地 `local` 默认 + S3 兼容协议 `s3`）、文件上传/下载/预签名短链/删除、文件安全校验（扩展名白名单、真实 MIME 嗅探、SVG/HTML 强制附件下载）、以及平台级存储配置管理（敏感凭据 AES-256-GCM 加密落库），为后续 1.4 头像上传与 1.6 公告附件提供基础设施。

## 范围

- `contracts/openapi.yaml`：新增 `file` 标签、文件管理与存储配置接口、短时票据下载接口。
- `db/migrations/{postgres,mysql}/000006_add_file_storage.{up,down}.sql`：`sys_storage_config`、`sys_file`、权限 `4000 / 4100..4103 / 4200..4203` 与标准套餐 `package_id=1` 授权。
- `backends/go/`：AES-GCM 加解密工具、`internal/pkg/storage`（`local` + 零依赖 SigV4 `s3`）、`internal/module/file`、单元与内嵌 PG 集成测试。
- `web/`：`/files/list` 文件管理页与 `/files/storage` 存储配置页（双语 `zh-CN` / `en-US`）。
