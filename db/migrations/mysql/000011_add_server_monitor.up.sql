-- 000011 服务与缓存监控权限种子 (MySQL 8.0+)

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(2500, 2000, 'menu',   '服务监控',   'menu.monitor.server',      'monitor:server:view',  '/monitor/server', 'Server',   5, TRUE, TRUE, TRUE, 'server-monitor', 1),
(2600, 2000, 'menu',   '缓存监控',   'menu.monitor.cache',       'monitor:cache:view',   '/monitor/cache',  'Database', 6, TRUE, TRUE, TRUE, 'server-monitor', 1),
(2601, 2600, 'button', '删除缓存键', 'perm.monitor.cache.delete','monitor:cache:delete', '',                '',         1, TRUE, TRUE, TRUE, 'server-monitor', 1);
