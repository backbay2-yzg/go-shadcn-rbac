-- 000021 回滚 MFA (TOTP)（MySQL 8.0+）

DELETE FROM sys_role_permission WHERE permission_id = 1109;
DELETE FROM sys_tenant_package_permission WHERE permission_id = 1109;
DELETE FROM sys_permission WHERE id = 1109;

ALTER TABLE sys_user_session DROP COLUMN impersonated;
ALTER TABLE sys_role DROP COLUMN require_mfa;
DROP TABLE IF EXISTS sys_user_mfa;
