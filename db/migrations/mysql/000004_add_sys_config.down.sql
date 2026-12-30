DELETE FROM sys_role_permission WHERE permission_id BETWEEN 1700 AND 1703;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 1700 AND 1703;
DELETE FROM sys_permission WHERE id BETWEEN 1700 AND 1703;

DROP TABLE IF EXISTS sys_tenant_config;
DROP TABLE IF EXISTS sys_config;
