# 2.4 角色分配用户与管理员解锁

- **Tier**: M
- **Status**: Archived
- **Created**: 2026-12-30
- **Affected Layers**: `contracts` / `db` / `backends/go` / `web`
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.2 2.4)

## 1. Goal

1. 新增管理员解除登录锁定接口 `POST /system/users/{id}/unlock`（权限 `system:user:unlock`，ID `1108`），立即清除失败锁定缓存键 `login:fail:<tid>:<username>`。
2. 新增角色视角管理分配用户接口：`GET /system/roles/{id}/users`（支持按 `assigned=true|false` 筛选）、`POST /system/roles/{id}/users`（批量授权）与 `POST /system/roles/{id}/users/unassign`（批量取消授权），内置角色保留越权保护并自动刷新权限缓存。
3. 前端角色管理页新增"分配用户"弹窗，用户管理页新增"解锁"操作按钮（双语 `zh-CN` / `en-US`）。

## 2. Execution Checklist

- [x] 更新 `contracts/openapi.yaml`（`/system/users/{id}/unlock`、`/system/roles/{id}/users*` 与 `RoleUserItem`）
- [x] 新增成对迁移 `000013_add_user_unlock_perm.{up,down}.sql`（PG + MySQL）与权限 `1108`
- [x] 实现 Go `user.Unlock`、`role/users.go`、路由注册与 `TestRoleUsersAndUnlock`
- [x] 生成前端类型并实现角色分配用户弹窗、用户解锁按钮与双语文案
- [x] 通过 M 级验收并归档
