-- 000004 参数配置（全局定义 + 租户覆盖表）与权限/内置参数种子 (MySQL 8.0+)

CREATE TABLE sys_config (
    id             BIGINT        NOT NULL PRIMARY KEY,
    config_key     VARCHAR(128)  NOT NULL,
    name           VARCHAR(128)  NOT NULL,
    config_value   TEXT          NULL,
    value_type     VARCHAR(16)   NOT NULL DEFAULT 'string',
    group_name     VARCHAR(64)   NOT NULL DEFAULT 'general',
    overridable    TINYINT(1)    NOT NULL DEFAULT 0,
    public_visible TINYINT(1)    NOT NULL DEFAULT 0,
    builtin        TINYINT(1)    NOT NULL DEFAULT 0,
    remark         VARCHAR(255)  NOT NULL DEFAULT '',
    created_at     DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at     DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at     BIGINT        NOT NULL DEFAULT 0,
    UNIQUE KEY uk_sys_config_key (config_key, deleted_at),
    KEY idx_sys_config_group (group_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_tenant_config (
    id           BIGINT        NOT NULL PRIMARY KEY,
    tenant_id    BIGINT        NOT NULL,
    config_key   VARCHAR(128)  NOT NULL,
    config_value TEXT          NULL,
    updated_by   BIGINT        NOT NULL DEFAULT 0,
    created_at   DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at   DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_tenant_config_key (tenant_id, config_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 权限种子（系统管理 1700..1703）
INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(1700, 1000, 'menu',   '参数配置', 'menu.system.configs',      'system:config:list',   '/system/configs', 'Cog', 7, TRUE, TRUE, FALSE, '', 1),
(1701, 1700, 'button', '新增参数', 'perm.system.config.create','system:config:create', '',                '',    1, TRUE, TRUE, TRUE,  '', 1),
(1702, 1700, 'button', '修改参数', 'perm.system.config.update','system:config:update', '',                '',    2, TRUE, TRUE, FALSE, '', 1),
(1703, 1700, 'button', '删除参数', 'perm.system.config.delete','system:config:delete', '',                '',    3, TRUE, TRUE, TRUE,  '', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id BETWEEN 1700 AND 1703 AND platform_only = FALSE;

-- 内置系统参数种子
INSERT INTO sys_config (id, config_key, name, config_value, value_type, group_name, overridable, public_visible, builtin, remark) VALUES
(1, 'sys.app.name',                       '系统显示名称',         'RBAC Admin', 'string', 'general',  TRUE,  TRUE,  TRUE, '前端展示的应用品牌名称'),
(2, 'security.captcha.mode',              '登录验证码模式',       'off',        'string', 'security', TRUE,  TRUE,  TRUE, 'off | afterFailures | always'),
(3, 'security.captcha.afterFailures',     '触发验证码失败次数',   '2',          'int',    'security', TRUE,  FALSE, TRUE, 'afterFailures 模式下连续失败达到该次数后要求验证码'),
(4, 'security.password.minLength',        '密码最小长度',         '6',          'int',    'security', TRUE,  TRUE,  TRUE, '用户密码最小字符数'),
(5, 'security.password.requireComplexity','密码复杂度要求',       'false',      'bool',   'security', TRUE,  TRUE,  TRUE, '开启后要求同时包含大小写字母与数字'),
(6, 'security.password.maxAgeDays',       '密码有效期（天）',     '0',          'int',    'security', TRUE,  FALSE, TRUE, '0 表示永不过期'),
(7, 'security.password.historyCount',     '禁止复用历史密码次数', '0',          'int',    'security', TRUE,  FALSE, TRUE, '0 表示不限制历史密码复用'),
(8, 'security.register.enabled',          '开放用户自助注册',     'false',      'bool',   'security', TRUE,  TRUE,  TRUE, '开启后登录页显示注册入口'),
(9, 'audit.log.retentionDays',            '日志保留天数',         '90',         'int',    'audit',    FALSE, FALSE, TRUE, '登录与操作日志自动清理保留天数');
