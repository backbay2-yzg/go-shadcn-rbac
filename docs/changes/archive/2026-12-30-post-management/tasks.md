# 1.5 岗位管理任务清单

- [x] 更新 `contracts/openapi.yaml`（`post` 标签、岗位 CRUD/options 接口、用户 `posts`/`postIds`/`postId`）
- [x] 新增成对迁移 `000007_add_post.{up,down}.sql`（PG + MySQL）与权限种子 `1600..1604`
- [x] 实现 Go `model.Post` / `model.UserPost`、`internal/module/post`、用户多岗位联动、i18n、路由与 `TestPostManagement`
- [x] 生成前端类型并实现 `/system/posts` 页面、用户页岗位列/表单多选与双语文案
- [x] 完成 L 级验收（preflight、Go vet/unit/embedded PG、Web build/lint/test）、更新规格并归档
