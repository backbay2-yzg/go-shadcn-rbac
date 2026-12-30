-- 000022 租户品牌可覆盖公开参数（PostgreSQL）

INSERT INTO sys_config (id, config_key, name, config_value, value_type, group_name, overridable, public_visible, builtin, remark) VALUES
(13, 'sys.app.logo',       '系统 Logo 地址', '', 'string', 'general', TRUE, TRUE, TRUE, '租户可自定义登录页与侧边栏 Logo 图片 URL'),
(14, 'sys.login.subtitle', '登录页副标题',   '', 'string', 'general', TRUE, TRUE, TRUE, '租户可自定义登录页品牌副标题文案');
