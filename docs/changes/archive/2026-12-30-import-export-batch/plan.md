# 2.3 导入导出与批量操作

- **Tier**: M
- **Status**: Archived
- **Created**: 2026-12-30
- **Affected Layers**: `contracts` / `db` / `backends/go` / `web`
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.2 2.3)

## 1. Goal

1. 新增用户模板下载（按 `Accept-Language` 输出中/英表头 UTF-8 BOM CSV）、用户批量导入（逐行校验并返回成功/失败明细报告）、用户与角色 CSV 导出（遵循数据权限过滤）。
2. 新增用户批量删除与批量启停接口（跳过越权目标并保护自身账号）。
3. 前端用户页接入多选批量操作、导出 CSV 与导入弹窗（下载模板 + 上传 + 明细报告），角色页接入导出 CSV。

## 2. Execution Checklist

- [x] 更新 `contracts/openapi.yaml`（导入模板/导入/导出/批量删除/批量启停接口与 Schema）
- [x] 新增成对迁移 `000012_add_import_export_perms.{up,down}.sql`（PG + MySQL）与权限 `1106`, `1107`, `1206`
- [x] 实现 Go `user/io.go`、`role/export.go`、路由注册与 `TestImportExportAndBatch`
- [x] 生成前端类型并升级用户页、角色页与双语文案
- [x] 通过 M 级验收并归档
