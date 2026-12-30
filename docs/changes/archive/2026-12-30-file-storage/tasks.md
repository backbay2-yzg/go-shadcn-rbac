# 1.3 文件存储任务清单

- [x] 更新 `contracts/openapi.yaml`（`file` 标签、文件管理、票据下载、存储配置接口与 Schema）
- [x] 新增成对迁移 `000006_add_file_storage.{up,down}.sql`（PG + MySQL）与权限种子 `4000 / 4100..4103 / 4200..4203`
- [x] 实现 AES-GCM 加解密与 `internal/pkg/storage`（`local` + 零依赖 SigV4 `s3` + 单测）
- [x] 实现 `internal/module/file`、路由注册、i18n 与内嵌 PG 集成测试 `TestFileStorage`
- [x] 生成前端类型并实现 `/files/list` 与 `/files/storage` 页面及 `zh-CN`/`en-US` 翻译
- [x] 完成 L 级验收（preflight、Go vet/unit/embedded PG、Web build/lint/test）、更新 `docs/specs/file-storage.md` 并归档
