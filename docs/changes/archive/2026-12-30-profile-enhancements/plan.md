# 1.4 个人中心增强

- **Tier**: M
- **Status**: Archived
- **Created**: 2026-12-30
- **Affected Layers**: `contracts` / `backends/go` / `web`
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.1 1.4)

## 1. Goal

1. 新增本人头像上传接口 `POST /auth/me/avatar`（复用 1.3 文件存储 `bizType=avatar`，仅允许光栅图片，库内存 `file:<id>`，读取 `/auth/me` 自动转为短时访问链接）。
2. 新增本人活跃会话查询 `GET /auth/me/sessions` 与自助下线 `DELETE /auth/me/sessions/{id}`（仅限操作本人非当前会话）。
3. 新增本人登录记录查询 `GET /auth/me/login-logs`。
4. 升级前端 `/profile` 页面：头像上传预览、我的会话自助下线、我的登录记录表格（双语 `zh-CN` / `en-US`）。

## 2. Execution Checklist

- [x] 更新 `contracts/openapi.yaml`（`/auth/me/avatar`, `/auth/me/sessions`, `/auth/me/sessions/{id}`, `/auth/me/login-logs`）
- [x] 实现 Go `auth` 服务与处理器、路由注册、i18n 与集成测试 `TestProfileEnhancements`
- [x] 重新生成前端类型并增强 `/profile` 页面与双语文案
- [x] 通过 M 级验收（preflight、Go vet/unit/embedded PG、Web build/lint/test）、更新 `docs/specs/core-rbac.md` 并归档
