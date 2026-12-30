-- 000007 回滚岗位管理 (MySQL 8.0+)

DELETE FROM sys_role_permission WHERE permission_id BETWEEN 1600 AND 1699;
DELETE FROM sys_tenant_package_permission WHERE permission_id BETWEEN 1600 AND 1699;
DELETE FROM sys_permission WHERE id BETWEEN 1600 AND 1699;

DROP TABLE IF EXISTS sys_user_post;
DROP TABLE IF EXISTS sys_post;
