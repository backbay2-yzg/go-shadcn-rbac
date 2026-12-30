-- 000015 回滚开发工具目录与接口文档菜单 (MySQL 8.0+)

DELETE FROM sys_role_permission WHERE permission_id IN (6000, 6200);
DELETE FROM sys_tenant_package_permission WHERE permission_id IN (6000, 6200);
DELETE FROM sys_permission WHERE id IN (6000, 6200);
