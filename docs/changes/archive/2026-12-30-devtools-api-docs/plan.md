# 2.6 接口文档页（开发工具 `devtools`）

- **Tier**: M
- **Status**: Archived
- **Created**: 2026-12-30
- **Affected Layers**: `contracts` / `db` / `backends/go` / `web`
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.2 2.6)

## 1. Goal

1. 新增开发工具目录 `6000`（`/devtools`）与接口文档菜单 `6200`（`/devtools/api-docs`，`feature='devtools'`，`platform_only=TRUE`）。
2. 新增 `GET /devtools/openapi`（`x-feature: devtools`，仅 `app.env=dev` 且 `features.devtools=true` 时生效，生产环境恒返回 `40400`），解析并返回 `contracts/openapi.yaml` 的结构化接口清单与原始 YAML。
3. 实现零外部 CDN 依赖的交互式接口文档页 `/devtools/api-docs`：按 Tag/关键词筛选、展示方法/路径/`x-permission`/`x-feature`、在线调试请求、下载与复制原始 YAML（双语 `zh-CN` / `en-US`）。

## 2. Execution Checklist

- [x] 更新 `contracts/openapi.yaml`（`devtools` 标签与 `GET /devtools/openapi`）
- [x] 新增成对迁移 `000015_add_devtools_apidocs.{up,down}.sql`（PG + MySQL）与权限 `6000`, `6200`
- [x] 实现 Go `internal/module/devtools`、路由注册与 `TestDevtoolsApiDocs`（验证 prod 环境恒关闭）
- [x] 生成前端类型并实现 `/devtools/api-docs` 交互文档页与双语文案
- [x] 通过 M 级验收并归档
