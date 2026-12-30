-- 000012 用户导入导出与角色导出按钮权限 (MySQL 8.0+)

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(1106, 1100, 'button', '导入用户', 'perm.system.user.import', 'system:user:import', '', '', 6, TRUE, TRUE, FALSE, '', 1),
(1107, 1100, 'button', '导出用户', 'perm.system.user.export', 'system:user:export', '', '', 7, TRUE, TRUE, FALSE, '', 1),
(1206, 1200, 'button', '导出角色', 'perm.system.role.export', 'system:role:export', '', '', 6, TRUE, TRUE, FALSE, '', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id IN (1106, 1107, 1206) AND platform_only = FALSE;
