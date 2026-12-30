-- 000012 回滚用户导入导出与角色导出权限 (MySQL 8.0+)

DELETE FROM sys_role_permission WHERE permission_id IN (1106, 1107, 1206);
DELETE FROM sys_tenant_package_permission WHERE permission_id IN (1106, 1107, 1206);
DELETE FROM sys_permission WHERE id IN (1106, 1107, 1206);
