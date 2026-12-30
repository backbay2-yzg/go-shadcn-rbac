-- 000014 回滚安全加固内置参数 (MySQL 8.0+)

DELETE FROM sys_tenant_config WHERE config_key IN ('security.ip.blacklist', 'security.ratelimit.rpm', 'security.session.maxConcurrent');
DELETE FROM sys_config WHERE id IN (10, 11, 12);
