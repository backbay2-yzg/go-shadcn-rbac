-- 000008 通知公告模块 (MySQL 8.0+)

CREATE TABLE sys_notice (
    id             BIGINT       NOT NULL PRIMARY KEY,
    tenant_id      BIGINT       NOT NULL,
    title          VARCHAR(128) NOT NULL,
    notice_type    VARCHAR(32)  NOT NULL DEFAULT 'announcement',
    content        MEDIUMTEXT   NULL,
    attachment_ids TEXT         NULL,
    status         SMALLINT     NOT NULL DEFAULT 2,
    published_at   DATETIME(3)  NULL,
    created_by     BIGINT       NOT NULL DEFAULT 0,
    created_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at     BIGINT       NOT NULL DEFAULT 0,
    KEY idx_notice_tenant_status (tenant_id, status, published_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_notice_read (
    tenant_id BIGINT      NOT NULL,
    notice_id BIGINT      NOT NULL,
    user_id   BIGINT      NOT NULL,
    read_at   DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (notice_id, user_id),
    KEY idx_notice_read_user (tenant_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 消息中心目录与通知公告菜单权限 (5000, 5100..5104)
INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(5000, 0,    'dir',    '消息中心', 'menu.message._self',       '',                      '/message',         'Bell', 50, TRUE, TRUE, FALSE, '',       1),
(5100, 5000, 'menu',   '通知公告', 'menu.message.notices',     'message:notice:list',   '/message/notices', 'Bell',  1, TRUE, TRUE, FALSE, 'notice', 1),
(5101, 5100, 'button', '公告详情', 'perm.message.notice.query','message:notice:query',  '',                 '',      1, TRUE, TRUE, FALSE, 'notice', 1),
(5102, 5100, 'button', '新增公告', 'perm.message.notice.create','message:notice:create','',                 '',      2, TRUE, TRUE, FALSE, 'notice', 1),
(5103, 5100, 'button', '修改公告', 'perm.message.notice.update','message:notice:update','',                 '',      3, TRUE, TRUE, FALSE, 'notice', 1),
(5104, 5100, 'button', '删除公告', 'perm.message.notice.delete','message:notice:delete','',                 '',      4, TRUE, TRUE, FALSE, 'notice', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id BETWEEN 5000 AND 5199 AND platform_only = FALSE;
