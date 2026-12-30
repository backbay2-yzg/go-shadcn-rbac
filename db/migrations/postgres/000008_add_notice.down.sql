-- 000008 回滚通知公告模块 (PostgreSQL)

DELETE FROM sys_role_permission WHERE permission_id BETWEEN 5000 AND 5199;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 5000 AND 5199;
DELETE FROM sys_permission WHERE id BETWEEN 5000 AND 5199;

DROP TABLE IF EXISTS sys_notice_read;
DROP TABLE IF EXISTS sys_notice;
