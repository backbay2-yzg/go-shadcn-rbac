DROP INDEX idx_user_tenant_phone ON sys_user;
DROP INDEX idx_user_tenant_email ON sys_user;
DROP TABLE IF EXISTS sys_user_password_history;
ALTER TABLE sys_user DROP COLUMN must_change_pwd;
ALTER TABLE sys_user DROP COLUMN pwd_changed_at;
