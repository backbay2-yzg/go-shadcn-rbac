-- 000026 回滚字典管理与存储配置租户化（MySQL 8.0+）

DELETE FROM sys_role_permission WHERE tenant_id <> 1 AND (permission_id BETWEEN 1500 AND 1503 OR permission_id BETWEEN 4200 AND 4203);
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 1500 AND 1503 OR permission_id BETWEEN 4200 AND 4203;
UPDATE sys_permission SET platform_only = TRUE WHERE id BETWEEN 1500 AND 1503 OR id BETWEEN 4200 AND 4203;

DELETE FROM sys_file WHERE storage_id IN (SELECT id FROM sys_storage_config WHERE tenant_id <> 1);
DELETE FROM sys_storage_config WHERE tenant_id <> 1;
DROP INDEX idx_storage_config_tenant ON sys_storage_config;
DROP INDEX uk_storage_config_name ON sys_storage_config;
ALTER TABLE sys_storage_config DROP COLUMN tenant_id;
CREATE UNIQUE INDEX uk_storage_config_name ON sys_storage_config (name, deleted_at);

DELETE FROM sys_dict_data WHERE tenant_id <> 1;
DROP INDEX idx_dict_data_tenant_type ON sys_dict_data;
DROP INDEX uk_dict_data_value ON sys_dict_data;
ALTER TABLE sys_dict_data DROP COLUMN tenant_id;
CREATE UNIQUE INDEX uk_dict_data_value ON sys_dict_data (type_code, value, deleted_at);

DELETE FROM sys_dict_type WHERE tenant_id <> 1;
DROP INDEX idx_dict_type_tenant ON sys_dict_type;
DROP INDEX uk_dict_type_code ON sys_dict_type;
ALTER TABLE sys_dict_type DROP COLUMN overridable;
ALTER TABLE sys_dict_type DROP COLUMN builtin;
ALTER TABLE sys_dict_type DROP COLUMN tenant_id;
CREATE UNIQUE INDEX uk_dict_type_code ON sys_dict_type (code, deleted_at);
