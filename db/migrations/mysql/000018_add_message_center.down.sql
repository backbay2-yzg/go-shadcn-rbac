-- 000018 回滚消息中心（MySQL 8.0+）

DELETE FROM sys_role_permission WHERE permission_id BETWEEN 5200 AND 5299;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 5200 AND 5299;
DELETE FROM sys_permission WHERE id BETWEEN 5200 AND 5299;

DROP TABLE IF EXISTS sys_message;
