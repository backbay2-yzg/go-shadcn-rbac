-- 000006 回滚文件存储与存储配置 (PostgreSQL)

DELETE FROM sys_role_permission WHERE permission_id BETWEEN 4000 AND 4299;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 4000 AND 4299;
DELETE FROM sys_permission WHERE id BETWEEN 4000 AND 4299;

DROP TABLE IF EXISTS sys_file;
DROP TABLE IF EXISTS sys_storage_config;
