# 通知公告活规格（Notice Specification）

本规格描述可选模块 `notice` 的数据模型、功能开关策略、接口契约与前端体验。

## 1. 功能开关与权限号段

- 功能开关：`notice`（未开启时 fail-closed，接口由 `Feature` 中间件返回 `40400`，菜单由 `VisiblePermissions` 隐藏，前端顶栏 `NoticeBell` 不渲染）。
- 权限 ID：`5000` 目录（消息中心 `/message`）、`5100..5104` 通知公告菜单与详情/新增/修改/删除按钮（均声明 `feature = 'notice'`，授权标准租户套餐 `package_id = 1`）。

## 2. 数据表、附件安全与接口行为

- `sys_notice`（租户表，软删）：`status = 1` 为已发布、`status = 2` 为草稿；首次发布时记录 `published_at`；支持 Markdown 正文（契约上界 `65536` 字符，PostgreSQL 使用 `TEXT NULL`、MySQL 8.0+ 使用 `MEDIUMTEXT NULL` 防 64 KB `TEXT` 溢出）与 `attachment_ids`（最多 `20` 个，引用 `sys_file` 的 `biz_type = 'notice'` 附件）。
- **附件归属与已发布公告下载可见性**：
  - 保存公告时，`notice.validateAttachments` 对引用的 `sys_file` 施加 `perm.DataScope` 校验，禁止绑定越权私有文件；
  - 下载/获取文件链接时，`file.loadForRead` 对「头像」「上传者本人」「具备 `files:file:download` 且在 `DataScope` 内」「被本租户已发布公告（`status = 1`）精确引用（`LIKE` 预筛选 + 精确 `decodeIDs` 匹配）的附件」放行；草稿公告（`status = 2`）附件不对非上传者暴露；所有未授权或不存在文件统一返回 `40400` 消除存在性侧信道。
- `sys_notice_read`（租户表，复合主键 `(notice_id, user_id)`）：记录用户已读状态，`POST /api/v1/message/notices/{id}/read` 幂等写入且标记 `x-audit: false`。
- `GET /api/v1/message/notices/published` 返回当前租户已发布公告列表、每条 `read` 状态及总 `unreadCount`，供顶栏 `NoticeBell` 展示未读角标与已读回执。
