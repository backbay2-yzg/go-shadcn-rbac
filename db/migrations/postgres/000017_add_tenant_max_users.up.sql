-- 000017 租户与套餐账号上限（PostgreSQL）

ALTER TABLE sys_tenant_package ADD COLUMN max_users INT NOT NULL DEFAULT 0;
ALTER TABLE sys_tenant ADD COLUMN max_users INT NOT NULL DEFAULT 0;
