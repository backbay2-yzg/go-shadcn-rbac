-- 000017 回滚租户与套餐账号上限（PostgreSQL）

ALTER TABLE sys_tenant DROP COLUMN max_users;
ALTER TABLE sys_tenant_package DROP COLUMN max_users;
