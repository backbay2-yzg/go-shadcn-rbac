-- 000023 回滚敏感字段展示脱敏权限（PostgreSQL）

DELETE FROM sys_role_permission WHERE permission_id = 1110;
DELETE FROM sys_tenant_package_permission WHERE permission_id = 1110;
DELETE FROM sys_permission WHERE id = 1110;
