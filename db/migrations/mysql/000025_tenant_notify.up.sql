-- 000025 通知渠道与消息模板租户化 + 短信云厂商字段（MySQL 8.0+）

ALTER TABLE sys_notify_channel ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE sys_notify_channel ALTER COLUMN tenant_id DROP DEFAULT;
DROP INDEX uk_sys_notify_channel_code ON sys_notify_channel;
CREATE UNIQUE INDEX uk_sys_notify_channel_code ON sys_notify_channel (tenant_id, code, deleted_at);
CREATE INDEX idx_sys_notify_channel_tenant ON sys_notify_channel (tenant_id, channel_type, is_default);

ALTER TABLE sys_notify_template ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE sys_notify_template ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE sys_notify_template ADD COLUMN sign_name VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE sys_notify_template ADD COLUMN provider_template_id VARCHAR(128) NOT NULL DEFAULT '';
DROP INDEX uk_sys_notify_template_code_locale ON sys_notify_template;
CREATE UNIQUE INDEX uk_sys_notify_template_code_locale ON sys_notify_template (tenant_id, code, locale, deleted_at);

-- 开放消息模板（5300..5303）与通知渠道（5400..5403）给租户，并授权标准套餐 1
UPDATE sys_permission SET platform_only = FALSE WHERE id BETWEEN 5300 AND 5403;

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, p.id FROM sys_permission p
WHERE p.id BETWEEN 5300 AND 5403
  AND p.platform_only = FALSE
  AND NOT EXISTS (
      SELECT 1 FROM sys_tenant_package_permission tpp
      WHERE tpp.package_id = 1 AND tpp.permission_id = p.id
  );
