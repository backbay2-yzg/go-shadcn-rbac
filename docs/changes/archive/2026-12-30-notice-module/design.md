# 1.6 通知公告设计

- `sys_notice`（租户表，软删：`id, tenant_id, title, notice_type, content, attachment_ids, status [1=已发布, 2=草稿], published_at, created_by, created_at, updated_at, deleted_at`）与 `sys_notice_read`（租户表，`PRIMARY KEY (notice_id, user_id)`）。
- 权限 ID：`5000` 目录（消息中心 `/message`，`feature=''`，由子菜单动态决定可见性）、`5100` 菜单 `/message/notices`（`feature='notice'`）及 `5101..5104`（query/create/update/delete），全部授权标准套餐 `package_id=1`。
- 接口均声明 `x-feature: notice`：管理端 CRUD `/message/notices*` + 普通用户已发布列表 `GET /message/notices/published`（含 `read` 与 `unreadCount`）+ 标记已读 `POST /message/notices/{id}/read`（`x-audit: false`）。
- 前端：管理页 `/message/notices` 支持 Markdown 编辑/预览、附件上传与下载；顶栏 `NoticeBell` 组件通过 `useFeature('notice')` 按需挂载。
