-- 000016 回滚开发工具代码生成菜单（MySQL 8.0+）

DELETE FROM sys_role_permission WHERE permission_id = 6100;
DELETE FROM sys_tenant_package_permission WHERE permission_id = 6100;
DELETE FROM sys_permission WHERE id = 6100;
