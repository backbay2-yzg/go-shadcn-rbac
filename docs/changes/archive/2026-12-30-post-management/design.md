# 1.5 岗位管理设计

- `sys_post`（租户表，软删，唯一索引 `(tenant_id, code, deleted_at)`）与 `sys_user_post`（租户关联表，复合主键 `(user_id, post_id)`）。
- 权限 ID：`1600` 菜单 `/system/posts`（`Briefcase`，`system:post:list`）、`1601..1604`（query/create/update/delete），全部授予标准套餐 `package_id = 1`。
- 删除岗位前校验 `sys_user_post` 引用计数，已被用户使用时返回 `40001`。
- 用户模块：`User` 新增 `posts: PostOption[]`，`UserUpdate` 新增可选 `postIds?: ID[]`，列表支持按 `postId` 筛选；删除用户同步清理 `sys_user_post`。
