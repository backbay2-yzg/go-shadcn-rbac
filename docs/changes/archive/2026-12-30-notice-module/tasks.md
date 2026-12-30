# 1.6 通知公告任务清单

- [x] 更新 `contracts/openapi.yaml`（`notice` 标签、管理端 CRUD 与已发布/已读接口，声明 `x-feature: notice`）
- [x] 新增成对迁移 `000008_add_notice.{up,down}.sql`（PG + MySQL）与权限种子 `5000 / 5100..5104`
- [x] 实现 Go `model.Notice` / `model.NoticeRead`、`internal/module/notice`、i18n、路由与集成测试 `TestNoticeModule`
- [x] 生成前端类型并实现 `/message/notices` 页面、顶栏 `NoticeBell` 组件与双语文案
- [x] 完成 L 级验收（preflight、Go vet/unit/embedded PG、Web build/lint/test）、创建 `docs/specs/notice.md` 并归档
