-- 000015 开发工具目录与接口文档菜单 (MySQL 8.0+)

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(6000, 0,    'dir',  '开发工具', 'menu.devtools._self',   '',                    '/devtools',          'Wrench',   60, TRUE, TRUE, TRUE, 'devtools', 1),
(6200, 6000, 'menu', '接口文档', 'menu.devtools.apiDocs', 'devtools:apidocs:view','/devtools/api-docs', 'BookOpen',  2, TRUE, TRUE, TRUE, 'devtools', 1);
