-- 000025 回滚通知渠道与消息模板租户化 + 短信云厂商字段（MySQL 8.0+）

DELETE FROM sys_role_permission WHERE tenant_id <> 1 AND permission_id BETWEEN 5300 AND 5403;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 5300 AND 5403;
UPDATE sys_permission SET platform_only = TRUE WHERE id BETWEEN 5300 AND 5403;

DELETE FROM sys_notify_template WHERE tenant_id <> 1;
DROP INDEX uk_sys_notify_template_code_locale ON sys_notify_template;
ALTER TABLE sys_notify_template DROP COLUMN provider_template_id;
ALTER TABLE sys_notify_template DROP COLUMN sign_name;
ALTER TABLE sys_notify_template DROP COLUMN tenant_id;
CREATE UNIQUE INDEX uk_sys_notify_template_code_locale ON sys_notify_template (code, locale, deleted_at);

DELETE FROM sys_notify_channel WHERE tenant_id <> 1;
DROP INDEX idx_sys_notify_channel_tenant ON sys_notify_channel;
DROP INDEX uk_sys_notify_channel_code ON sys_notify_channel;
ALTER TABLE sys_notify_channel DROP COLUMN tenant_id;
CREATE UNIQUE INDEX uk_sys_notify_channel_code ON sys_notify_channel (code, deleted_at);
