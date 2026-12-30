-- 000011 回滚服务与缓存监控权限种子 (MySQL 8.0+)

DELETE FROM sys_role_permission WHERE permission_id BETWEEN 2500 AND 2699;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 2500 AND 2699;
DELETE FROM sys_permission WHERE id BETWEEN 2500 AND 2699;
