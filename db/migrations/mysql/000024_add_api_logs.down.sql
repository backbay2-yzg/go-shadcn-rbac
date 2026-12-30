-- 000024 回滚 API 访问日志（MySQL 8.0+）

DELETE FROM sys_role_permission WHERE permission_id = 2700;
DELETE FROM sys_tenant_package_permission WHERE permission_id = 2700;
DELETE FROM sys_permission WHERE id = 2700;

DELETE FROM sys_tenant_config WHERE config_key = 'audit.apiLog.enabled';
DELETE FROM sys_config WHERE id = 15;

DROP TABLE IF EXISTS sys_api_log;
