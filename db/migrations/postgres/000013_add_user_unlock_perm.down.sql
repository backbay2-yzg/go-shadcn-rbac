-- 000013 回滚用户解锁按钮权限 (PostgreSQL)

DELETE FROM sys_role_permission WHERE permission_id = 1108;
DELETE FROM sys_tenant_package_permission WHERE permission_id = 1108;
DELETE FROM sys_permission WHERE id = 1108;
