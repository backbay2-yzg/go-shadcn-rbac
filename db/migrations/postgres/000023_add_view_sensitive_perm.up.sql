-- 000023 敏感字段展示脱敏权限（PostgreSQL）

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(1110, 1100, 'button', '查看敏感信息', 'perm.system.user.viewSensitive', 'system:user:viewSensitive', '', '', 10, TRUE, TRUE, FALSE, '', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id = 1110 AND platform_only = FALSE;
