-- 000022 回滚租户品牌参数（PostgreSQL）

DELETE FROM sys_tenant_config WHERE config_key IN ('sys.app.logo', 'sys.login.subtitle');
DELETE FROM sys_config WHERE id IN (13, 14);
