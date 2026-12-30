-- 000009 日志增强按钮权限 (MySQL 8.0+)

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(2201, 2200, 'button', '导出登录日志', 'perm.monitor.loginLog.export', 'monitor:loginLog:export', '', '', 1, TRUE, TRUE, FALSE, '', 1),
(2202, 2200, 'button', '删除登录日志', 'perm.monitor.loginLog.delete', 'monitor:loginLog:delete', '', '', 2, TRUE, TRUE, FALSE, '', 1),
(2301, 2300, 'button', '导出操作日志', 'perm.monitor.operLog.export',  'monitor:operLog:export',  '', '', 1, TRUE, TRUE, FALSE, '', 1),
(2302, 2300, 'button', '删除操作日志', 'perm.monitor.operLog.delete',  'monitor:operLog:delete',  '', '', 2, TRUE, TRUE, FALSE, '', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id IN (2201, 2202, 2301, 2302) AND platform_only = FALSE;
