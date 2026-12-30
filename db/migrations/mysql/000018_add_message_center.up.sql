-- 000018 消息中心：站内信表与权限（MySQL 8.0+）

CREATE TABLE sys_message (
    id          BIGINT       NOT NULL PRIMARY KEY,
    tenant_id   BIGINT       NOT NULL,
    user_id     BIGINT       NOT NULL,
    sender_id   BIGINT       NOT NULL DEFAULT 0,
    sender_name VARCHAR(64)  NOT NULL DEFAULT '',
    category    VARCHAR(32)  NOT NULL DEFAULT 'system',
    title       VARCHAR(200) NOT NULL,
    content     TEXT         NULL,
    read_at     DATETIME(3)  NULL,
    created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at  BIGINT       NOT NULL DEFAULT 0,
    KEY idx_sys_message_inbox (tenant_id, user_id, deleted_at, read_at, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(5200, 5000, 'menu',   '站内信',     'menu.message.inbox',       'message:inbox:list',   '/message/inbox', 'Mail', 2, TRUE, TRUE, FALSE, 'message', 1),
(5201, 5200, 'button', '发送站内信', 'perm.message.inbox.send',  'message:inbox:send',   '',               '',     1, TRUE, TRUE, FALSE, 'message', 1),
(5202, 5200, 'button', '删除站内信', 'perm.message.inbox.delete','message:inbox:delete', '',               '',     2, TRUE, TRUE, FALSE, 'message', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id BETWEEN 5200 AND 5299 AND platform_only = FALSE;
