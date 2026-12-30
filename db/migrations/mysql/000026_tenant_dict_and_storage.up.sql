-- 000026 字典管理与存储配置租户化（MySQL 8.0+）

-- 1. sys_dict_type 租户化 + 内置/可覆盖标记
ALTER TABLE sys_dict_type ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE sys_dict_type ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE sys_dict_type ADD COLUMN builtin TINYINT(1) NOT NULL DEFAULT 0;
ALTER TABLE sys_dict_type ADD COLUMN overridable TINYINT(1) NOT NULL DEFAULT 0;
UPDATE sys_dict_type SET builtin = TRUE, overridable = FALSE WHERE id IN (1, 2, 3, 4);
DROP INDEX uk_dict_type_code ON sys_dict_type;
CREATE UNIQUE INDEX uk_dict_type_code ON sys_dict_type (tenant_id, code, deleted_at);
CREATE INDEX idx_dict_type_tenant ON sys_dict_type (tenant_id, status);

-- 2. sys_dict_data 租户化
ALTER TABLE sys_dict_data ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE sys_dict_data ALTER COLUMN tenant_id DROP DEFAULT;
DROP INDEX uk_dict_data_value ON sys_dict_data;
CREATE UNIQUE INDEX uk_dict_data_value ON sys_dict_data (tenant_id, type_code, value, deleted_at);
CREATE INDEX idx_dict_data_tenant_type ON sys_dict_data (tenant_id, type_code, sort);

-- 3. sys_storage_config 租户化
ALTER TABLE sys_storage_config ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE sys_storage_config ALTER COLUMN tenant_id DROP DEFAULT;
DROP INDEX uk_storage_config_name ON sys_storage_config;
CREATE UNIQUE INDEX uk_storage_config_name ON sys_storage_config (tenant_id, name, deleted_at);
CREATE INDEX idx_storage_config_tenant ON sys_storage_config (tenant_id, is_default, status);

-- 4. 权限调整：
--    - 字典管理（1500..1503）开放给租户并默认授权标准套餐 1
--    - 存储配置（4200..4203）解除平台专属锁死，但不默认写入标准套餐 1（由平台按需授予企业套餐）
UPDATE sys_permission SET platform_only = FALSE WHERE id BETWEEN 1500 AND 1503;

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, p.id FROM sys_permission p
WHERE p.id BETWEEN 1500 AND 1503
  AND p.platform_only = FALSE
  AND NOT EXISTS (
      SELECT 1 FROM sys_tenant_package_permission tpp
      WHERE tpp.package_id = 1 AND tpp.permission_id = p.id
  );

UPDATE sys_permission SET platform_only = FALSE WHERE id BETWEEN 4200 AND 4203;
