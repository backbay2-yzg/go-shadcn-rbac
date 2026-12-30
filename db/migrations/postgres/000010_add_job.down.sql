-- 000010 回滚定时任务 (PostgreSQL)

DELETE FROM sys_role_permission WHERE permission_id BETWEEN 2400 AND 2499;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 2400 AND 2499;
DELETE FROM sys_permission WHERE id BETWEEN 2400 AND 2499;

DROP TABLE IF EXISTS sys_job_log;
DROP TABLE IF EXISTS sys_job;
