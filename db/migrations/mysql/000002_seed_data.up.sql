-- 000002 初始数据（PostgreSQL 与 MySQL 通用语法，两个目录内容一致）

-- ---------- 菜单与按钮权限 ----------
-- 列：id, parent_id, type, title, code, path, icon, sort, visible, keep_alive, platform_only, feature
INSERT INTO sys_permission (id, parent_id, type, title, code, path, icon, sort, visible, keep_alive, platform_only, feature) VALUES
(1000, 0,    'dir',    '系统管理', '',                    '/system',              'Settings',     10, TRUE, TRUE, FALSE, ''),
(1100, 1000, 'menu',   '用户管理', 'system:user:list',    '/system/users',        'Users',        1,  TRUE, TRUE, FALSE, ''),
(1101, 1100, 'button', '用户详情', 'system:user:query',   '', '', 1, TRUE, TRUE, FALSE, ''),
(1102, 1100, 'button', '新增用户', 'system:user:create',  '', '', 2, TRUE, TRUE, FALSE, ''),
(1103, 1100, 'button', '修改用户', 'system:user:update',  '', '', 3, TRUE, TRUE, FALSE, ''),
(1104, 1100, 'button', '删除用户', 'system:user:delete',  '', '', 4, TRUE, TRUE, FALSE, ''),
(1105, 1100, 'button', '重置密码', 'system:user:resetPwd','', '', 5, TRUE, TRUE, FALSE, ''),
(1200, 1000, 'menu',   '角色管理', 'system:role:list',    '/system/roles',        'ShieldCheck',  2,  TRUE, TRUE, FALSE, ''),
(1201, 1200, 'button', '角色详情', 'system:role:query',   '', '', 1, TRUE, TRUE, FALSE, ''),
(1202, 1200, 'button', '新增角色', 'system:role:create',  '', '', 2, TRUE, TRUE, FALSE, ''),
(1203, 1200, 'button', '修改角色', 'system:role:update',  '', '', 3, TRUE, TRUE, FALSE, ''),
(1204, 1200, 'button', '删除角色', 'system:role:delete',  '', '', 4, TRUE, TRUE, FALSE, ''),
(1205, 1200, 'button', '分配权限', 'system:role:assign',  '', '', 5, TRUE, TRUE, FALSE, ''),
(1300, 1000, 'menu',   '菜单管理', 'system:menu:list',    '/system/menus',        'ListTree',     3,  TRUE, TRUE, TRUE,  ''),
(1301, 1300, 'button', '新增菜单', 'system:menu:create',  '', '', 1, TRUE, TRUE, TRUE,  ''),
(1302, 1300, 'button', '修改菜单', 'system:menu:update',  '', '', 2, TRUE, TRUE, TRUE,  ''),
(1303, 1300, 'button', '删除菜单', 'system:menu:delete',  '', '', 3, TRUE, TRUE, TRUE,  ''),
(1400, 1000, 'menu',   '部门管理', 'system:dept:list',    '/system/depts',        'Network',      4,  TRUE, TRUE, FALSE, ''),
(1401, 1400, 'button', '新增部门', 'system:dept:create',  '', '', 1, TRUE, TRUE, FALSE, ''),
(1402, 1400, 'button', '修改部门', 'system:dept:update',  '', '', 2, TRUE, TRUE, FALSE, ''),
(1403, 1400, 'button', '删除部门', 'system:dept:delete',  '', '', 3, TRUE, TRUE, FALSE, ''),
(1500, 1000, 'menu',   '字典管理', 'system:dict:list',    '/system/dicts',        'BookOpen',     5,  TRUE, TRUE, TRUE,  ''),
(1501, 1500, 'button', '新增字典', 'system:dict:create',  '', '', 1, TRUE, TRUE, TRUE,  ''),
(1502, 1500, 'button', '修改字典', 'system:dict:update',  '', '', 2, TRUE, TRUE, TRUE,  ''),
(1503, 1500, 'button', '删除字典', 'system:dict:delete',  '', '', 3, TRUE, TRUE, TRUE,  ''),
(2000, 0,    'dir',    '系统监控', '',                    '/monitor',             'Activity',     20, TRUE, TRUE, FALSE, ''),
(2100, 2000, 'menu',   '在线用户', 'monitor:online:list', '/monitor/online',      'MonitorSmartphone', 1, TRUE, TRUE, FALSE, ''),
(2101, 2100, 'button', '强制下线', 'monitor:online:kick', '', '', 1, TRUE, TRUE, FALSE, ''),
(2200, 2000, 'menu',   '登录日志', 'monitor:loginLog:list','/monitor/login-logs', 'LogIn',        2,  TRUE, TRUE, FALSE, ''),
(2300, 2000, 'menu',   '操作日志', 'monitor:operLog:list','/monitor/operation-logs','ScrollText', 3,  TRUE, TRUE, FALSE, ''),
(3000, 0,    'dir',    '租户管理', '',                    '/tenant',              'Building2',    30, TRUE, TRUE, TRUE,  'tenant'),
(3100, 3000, 'menu',   '租户列表', 'tenant:tenant:list',  '/tenant/tenants',      'Building',     1,  TRUE, TRUE, TRUE,  'tenant'),
(3101, 3100, 'button', '租户详情', 'tenant:tenant:query', '', '', 1, TRUE, TRUE, TRUE, 'tenant'),
(3102, 3100, 'button', '新增租户', 'tenant:tenant:create','', '', 2, TRUE, TRUE, TRUE, 'tenant'),
(3103, 3100, 'button', '修改租户', 'tenant:tenant:update','', '', 3, TRUE, TRUE, TRUE, 'tenant'),
(3104, 3100, 'button', '删除租户', 'tenant:tenant:delete','', '', 4, TRUE, TRUE, TRUE, 'tenant'),
(3200, 3000, 'menu',   '租户套餐', 'tenant:package:list', '/tenant/packages',     'Package',      2,  TRUE, TRUE, TRUE,  'tenant'),
(3201, 3200, 'button', '套餐详情', 'tenant:package:query','', '', 1, TRUE, TRUE, TRUE, 'tenant'),
(3202, 3200, 'button', '新增套餐', 'tenant:package:create','', '', 2, TRUE, TRUE, TRUE, 'tenant'),
(3203, 3200, 'button', '修改套餐', 'tenant:package:update','', '', 3, TRUE, TRUE, TRUE, 'tenant'),
(3204, 3200, 'button', '删除套餐', 'tenant:package:delete','', '', 4, TRUE, TRUE, TRUE, 'tenant');

-- ---------- 租户套餐：标准套餐 = 全部非平台专属权限 ----------
INSERT INTO sys_tenant_package (id, name, remark) VALUES (1, '标准套餐', '包含全部租户可用功能');
INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE platform_only = FALSE;

-- ---------- 平台租户（多租户关闭时即唯一租户） ----------
INSERT INTO sys_tenant (id, code, name, package_id, remark) VALUES (1, 'platform', '平台', 0, '平台租户，不可删除');

-- ---------- 部门 ----------
INSERT INTO sys_dept (id, tenant_id, parent_id, ancestors, name, sort) VALUES
(100, 1, 0,   '0',     '总公司', 0),
(101, 1, 100, '0,100', '研发部', 1),
(102, 1, 100, '0,100', '市场部', 2);

-- ---------- 角色 ----------
INSERT INTO sys_role (id, tenant_id, code, name, data_scope, sort, builtin, remark) VALUES
(1, 1, 'super_admin', '超级管理员', 'all',  0, TRUE,  '拥有全部权限'),
(2, 1, 'common',      '普通用户',   'self', 1, FALSE, '示例角色');

INSERT INTO sys_role_permission (tenant_id, role_id, permission_id) VALUES
(1, 2, 1000), (1, 2, 1100), (1, 2, 1101), (1, 2, 1400), (1, 2, 2000), (1, 2, 2200);

-- ---------- 管理员（密码 admin123） ----------
INSERT INTO sys_user (id, tenant_id, dept_id, username, password_hash, nickname, remark) VALUES
(1, 1, 100, 'admin', '$2a$10$JIb8cl2pxrbLrb35Vat0Ae64VSU4tdkiT7zDtiul8.szMaP5N8jbW', '管理员', '内置超级管理员');
INSERT INTO sys_user_role (tenant_id, user_id, role_id) VALUES (1, 1, 1);

-- ---------- 字典 ----------
INSERT INTO sys_dict_type (id, code, name, remark) VALUES
(1, 'sys_common_status', '通用状态', ''),
(2, 'sys_user_gender',   '用户性别', ''),
(3, 'sys_data_scope',    '数据范围', ''),
(4, 'sys_login_status',  '登录状态', '');

INSERT INTO sys_dict_data (id, type_code, label, value, tag_type, sort) VALUES
(1,  'sys_common_status', '启用', '1', 'default',     1),
(2,  'sys_common_status', '停用', '2', 'destructive', 2),
(3,  'sys_user_gender',   '未知', '0', 'outline',     0),
(4,  'sys_user_gender',   '男',   '1', 'secondary',   1),
(5,  'sys_user_gender',   '女',   '2', 'secondary',   2),
(6,  'sys_data_scope',    '全部数据',       'all',            '', 1),
(7,  'sys_data_scope',    '本部门及以下',   'dept_and_child', '', 2),
(8,  'sys_data_scope',    '本部门',         'dept',           '', 3),
(9,  'sys_data_scope',    '仅本人',         'self',           '', 4),
(10, 'sys_data_scope',    '自定义部门',     'custom',         '', 5),
(11, 'sys_login_status',  '成功', '1', 'default',     1),
(12, 'sys_login_status',  '失败', '2', 'destructive', 2);
