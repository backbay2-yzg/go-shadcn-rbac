-- 000019 回滚邮件 / 短信通知渠道模块（MySQL 8.0+）

DELETE FROM sys_role_permission WHERE permission_id BETWEEN 5300 AND 5599;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 5300 AND 5599;
DELETE FROM sys_permission WHERE id BETWEEN 5300 AND 5599;

DROP TABLE IF EXISTS sys_notify_log;
DROP TABLE IF EXISTS sys_notify_template;
DROP TABLE IF EXISTS sys_notify_channel;
