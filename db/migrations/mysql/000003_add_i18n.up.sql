-- 000003 i18n 基础设施：菜单与字典项支持 i18n_key，用户支持 locale / timezone 偏好（PG / MySQL 语法一致）

ALTER TABLE sys_permission ADD COLUMN i18n_key VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE sys_dict_data ADD COLUMN i18n_key VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE sys_user ADD COLUMN locale VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE sys_user ADD COLUMN timezone VARCHAR(64) NOT NULL DEFAULT '';

-- ---------- 回填基座菜单与按钮权限的 i18n_key ----------
UPDATE sys_permission SET i18n_key = 'menu.system'                 WHERE id = 1000;
UPDATE sys_permission SET i18n_key = 'menu.system.users'           WHERE id = 1100;
UPDATE sys_permission SET i18n_key = 'perm.system.user.query'      WHERE id = 1101;
UPDATE sys_permission SET i18n_key = 'perm.system.user.create'     WHERE id = 1102;
UPDATE sys_permission SET i18n_key = 'perm.system.user.update'     WHERE id = 1103;
UPDATE sys_permission SET i18n_key = 'perm.system.user.delete'     WHERE id = 1104;
UPDATE sys_permission SET i18n_key = 'perm.system.user.resetPwd'   WHERE id = 1105;
UPDATE sys_permission SET i18n_key = 'menu.system.roles'           WHERE id = 1200;
UPDATE sys_permission SET i18n_key = 'perm.system.role.query'      WHERE id = 1201;
UPDATE sys_permission SET i18n_key = 'perm.system.role.create'     WHERE id = 1202;
UPDATE sys_permission SET i18n_key = 'perm.system.role.update'     WHERE id = 1203;
UPDATE sys_permission SET i18n_key = 'perm.system.role.delete'     WHERE id = 1204;
UPDATE sys_permission SET i18n_key = 'perm.system.role.assign'     WHERE id = 1205;
UPDATE sys_permission SET i18n_key = 'menu.system.menus'           WHERE id = 1300;
UPDATE sys_permission SET i18n_key = 'perm.system.menu.create'     WHERE id = 1301;
UPDATE sys_permission SET i18n_key = 'perm.system.menu.update'     WHERE id = 1302;
UPDATE sys_permission SET i18n_key = 'perm.system.menu.delete'     WHERE id = 1303;
UPDATE sys_permission SET i18n_key = 'menu.system.depts'           WHERE id = 1400;
UPDATE sys_permission SET i18n_key = 'perm.system.dept.create'     WHERE id = 1401;
UPDATE sys_permission SET i18n_key = 'perm.system.dept.update'     WHERE id = 1402;
UPDATE sys_permission SET i18n_key = 'perm.system.dept.delete'     WHERE id = 1403;
UPDATE sys_permission SET i18n_key = 'menu.system.dicts'           WHERE id = 1500;
UPDATE sys_permission SET i18n_key = 'perm.system.dict.create'     WHERE id = 1501;
UPDATE sys_permission SET i18n_key = 'perm.system.dict.update'     WHERE id = 1502;
UPDATE sys_permission SET i18n_key = 'perm.system.dict.delete'     WHERE id = 1503;

UPDATE sys_permission SET i18n_key = 'menu.monitor'                WHERE id = 2000;
UPDATE sys_permission SET i18n_key = 'menu.monitor.online'         WHERE id = 2100;
UPDATE sys_permission SET i18n_key = 'perm.monitor.online.kick'    WHERE id = 2101;
UPDATE sys_permission SET i18n_key = 'menu.monitor.loginLogs'      WHERE id = 2200;
UPDATE sys_permission SET i18n_key = 'menu.monitor.operationLogs'  WHERE id = 2300;

UPDATE sys_permission SET i18n_key = 'menu.tenant'                 WHERE id = 3000;
UPDATE sys_permission SET i18n_key = 'menu.tenant.tenants'         WHERE id = 3100;
UPDATE sys_permission SET i18n_key = 'perm.tenant.tenant.query'    WHERE id = 3101;
UPDATE sys_permission SET i18n_key = 'perm.tenant.tenant.create'   WHERE id = 3102;
UPDATE sys_permission SET i18n_key = 'perm.tenant.tenant.update'   WHERE id = 3103;
UPDATE sys_permission SET i18n_key = 'perm.tenant.tenant.delete'   WHERE id = 3104;
UPDATE sys_permission SET i18n_key = 'menu.tenant.packages'        WHERE id = 3200;
UPDATE sys_permission SET i18n_key = 'perm.tenant.package.query'   WHERE id = 3201;
UPDATE sys_permission SET i18n_key = 'perm.tenant.package.create'  WHERE id = 3202;
UPDATE sys_permission SET i18n_key = 'perm.tenant.package.update'  WHERE id = 3203;
UPDATE sys_permission SET i18n_key = 'perm.tenant.package.delete'  WHERE id = 3204;

-- ---------- 回填基座字典项的 i18n_key ----------
UPDATE sys_dict_data SET i18n_key = 'dict.sys_common_status.1'          WHERE id = 1;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_common_status.2'          WHERE id = 2;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_user_gender.0'            WHERE id = 3;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_user_gender.1'            WHERE id = 4;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_user_gender.2'            WHERE id = 5;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_data_scope.all'           WHERE id = 6;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_data_scope.dept_and_child' WHERE id = 7;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_data_scope.dept'          WHERE id = 8;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_data_scope.self'          WHERE id = 9;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_data_scope.custom'        WHERE id = 10;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_login_status.1'           WHERE id = 11;
UPDATE sys_dict_data SET i18n_key = 'dict.sys_login_status.2'           WHERE id = 12;
