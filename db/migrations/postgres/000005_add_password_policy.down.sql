DROP INDEX IF EXISTS idx_user_tenant_phone;
DROP INDEX IF EXISTS idx_user_tenant_email;
DROP TABLE IF EXISTS sys_user_password_history;
ALTER TABLE sys_user DROP COLUMN must_change_pwd;
ALTER TABLE sys_user DROP COLUMN pwd_changed_at;
