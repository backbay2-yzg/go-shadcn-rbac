-- 000019 邮件 / 短信通知渠道模块（MySQL 8.0+）

CREATE TABLE sys_notify_channel (
    id           BIGINT       NOT NULL PRIMARY KEY,
    code         VARCHAR(64)  NOT NULL,
    name         VARCHAR(128) NOT NULL,
    channel_type VARCHAR(16)  NOT NULL,
    driver       VARCHAR(32)  NOT NULL,
    config_json  TEXT         NULL,
    is_default   TINYINT(1)   NOT NULL DEFAULT 0,
    status       SMALLINT     NOT NULL DEFAULT 1,
    remark       VARCHAR(255) NOT NULL DEFAULT '',
    created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at   BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_sys_notify_channel_code (code, deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_notify_template (
    id           BIGINT       NOT NULL PRIMARY KEY,
    code         VARCHAR(64)  NOT NULL,
    locale       VARCHAR(16)  NOT NULL DEFAULT 'zh-CN',
    channel_type VARCHAR(16)  NOT NULL,
    name         VARCHAR(128) NOT NULL,
    subject      VARCHAR(200) NOT NULL DEFAULT '',
    content      TEXT         NULL,
    status       SMALLINT     NOT NULL DEFAULT 1,
    remark       VARCHAR(255) NOT NULL DEFAULT '',
    created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at   BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_sys_notify_template_code_locale (code, locale, deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_notify_log (
    id            BIGINT       NOT NULL PRIMARY KEY,
    tenant_id     BIGINT       NOT NULL,
    channel_type  VARCHAR(16)  NOT NULL,
    driver        VARCHAR(32)  NOT NULL,
    template_code VARCHAR(64)  NOT NULL DEFAULT '',
    locale        VARCHAR(16)  NOT NULL DEFAULT '',
    recipient     VARCHAR(191) NOT NULL,
    subject       VARCHAR(200) NOT NULL DEFAULT '',
    content       MEDIUMTEXT   NULL,
    status        SMALLINT     NOT NULL DEFAULT 1,
    error_message VARCHAR(512) NOT NULL DEFAULT '',
    created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_sys_notify_log_tenant (tenant_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

INSERT INTO sys_notify_channel (id, code, name, channel_type, driver, config_json, is_default, status, remark) VALUES
(1, 'default_email', '默认控制台邮件', 'email', 'console', NULL, TRUE, 1, '本地与测试默认邮件驱动，直接输出日志'),
(2, 'default_sms',   '默认控制台短信', 'sms',   'console', NULL, TRUE, 1, '本地与测试默认短信驱动，直接输出日志');

INSERT INTO sys_notify_template (id, code, locale, channel_type, name, subject, content, status, remark) VALUES
(1, 'auth_verify_email', 'zh-CN', 'email', '邮箱验证码（中文）', '您的安全验证码', '您好，您的验证码为 {{code}}，{{minutes}} 分钟内有效，请勿泄露给他人。', 1, '注册与找回密码邮箱验证码'),
(2, 'auth_verify_email', 'en-US', 'email', 'Email Verification Code (EN)', 'Your Verification Code', 'Your verification code is {{code}}. It expires in {{minutes}} minutes. Do not share it with anyone.', 1, 'Email code for sign-up and password reset'),
(3, 'auth_verify_sms',   'zh-CN', 'sms',   '短信验证码（中文）', '', '【RBAC】您的验证码为 {{code}}，{{minutes}} 分钟内有效。', 1, '注册与找回密码短信验证码'),
(4, 'auth_verify_sms',   'en-US', 'sms',   'SMS Verification Code (EN)', '', '[RBAC] Your verification code is {{code}}. Valid for {{minutes}} minutes.', 1, 'SMS code for sign-up and password reset');

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(5300, 5000, 'menu',   '消息模板', 'menu.message.templates',      'message:template:list',   '/message/templates', 'FileText',   3, TRUE, TRUE, TRUE,  'notify', 1),
(5301, 5300, 'button', '新增模板', 'perm.message.template.create','message:template:create', '',                   '',           1, TRUE, TRUE, TRUE,  'notify', 1),
(5302, 5300, 'button', '修改模板', 'perm.message.template.update','message:template:update', '',                   '',           2, TRUE, TRUE, TRUE,  'notify', 1),
(5303, 5300, 'button', '删除模板', 'perm.message.template.delete','message:template:delete', '',                   '',           3, TRUE, TRUE, TRUE,  'notify', 1),
(5400, 5000, 'menu',   '通知渠道', 'menu.message.channels',       'message:channel:list',    '/message/channels',  'Network',    4, TRUE, TRUE, TRUE,  'notify', 1),
(5401, 5400, 'button', '新增渠道', 'perm.message.channel.create', 'message:channel:create',  '',                   '',           1, TRUE, TRUE, TRUE,  'notify', 1),
(5402, 5400, 'button', '修改渠道', 'perm.message.channel.update', 'message:channel:update',  '',                   '',           2, TRUE, TRUE, TRUE,  'notify', 1),
(5403, 5400, 'button', '删除渠道', 'perm.message.channel.delete', 'message:channel:delete',  '',                   '',           3, TRUE, TRUE, TRUE,  'notify', 1),
(5500, 5000, 'menu',   '发送日志', 'menu.message.sendLogs',       'message:sendLog:list',    '/message/send-logs', 'ScrollText', 5, TRUE, TRUE, FALSE, 'notify', 1),
(5501, 5500, 'button', '触发发送', 'perm.message.sendLog.send',   'message:sendLog:send',    '',                   '',           1, TRUE, TRUE, FALSE, 'notify', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id BETWEEN 5300 AND 5599 AND platform_only = FALSE;
