-- 000013 用户解锁按钮权限 (PostgreSQL)

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(1108, 1100, 'button', '解锁账号', 'perm.system.user.unlock', 'system:user:unlock', '', '', 8, TRUE, TRUE, FALSE, '', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id = 1108 AND platform_only = FALSE;
