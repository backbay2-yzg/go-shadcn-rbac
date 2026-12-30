-- 000009 回滚日志增强按钮权限 (PostgreSQL)

DELETE FROM sys_role_permission WHERE permission_id IN (2201, 2202, 2301, 2302);
DELETE FROM sys_tenant_package_permission WHERE permission_id IN (2201, 2202, 2301, 2302);
DELETE FROM sys_permission WHERE id IN (2201, 2202, 2301, 2302);
