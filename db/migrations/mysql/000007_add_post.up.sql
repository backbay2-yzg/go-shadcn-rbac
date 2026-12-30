-- 000007 岗位管理与用户岗位关联 (MySQL 8.0+)

CREATE TABLE sys_post (
    id         BIGINT       NOT NULL PRIMARY KEY,
    tenant_id  BIGINT       NOT NULL,
    code       VARCHAR(64)  NOT NULL,
    name       VARCHAR(64)  NOT NULL,
    sort       INT          NOT NULL DEFAULT 0,
    status     SMALLINT     NOT NULL DEFAULT 1,
    remark     VARCHAR(255) NOT NULL DEFAULT '',
    created_by BIGINT       NOT NULL DEFAULT 0,
    created_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_post_code (tenant_id, code, deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_user_post (
    tenant_id BIGINT NOT NULL,
    user_id   BIGINT NOT NULL,
    post_id   BIGINT NOT NULL,
    PRIMARY KEY (user_id, post_id),
    KEY idx_user_post_tenant (tenant_id, post_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 岗位管理菜单与按钮权限 (1600..1604)
INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(1600, 1000, 'menu',   '岗位管理', 'menu.system.posts',      'system:post:list',   '/system/posts', 'Briefcase', 6, TRUE, TRUE, FALSE, '', 1),
(1601, 1600, 'button', '岗位详情', 'perm.system.post.query', 'system:post:query',  '',              '',          1, TRUE, TRUE, FALSE, '', 1),
(1602, 1600, 'button', '新增岗位', 'perm.system.post.create','system:post:create', '',              '',          2, TRUE, TRUE, FALSE, '', 1),
(1603, 1600, 'button', '修改岗位', 'perm.system.post.update','system:post:update', '',              '',          3, TRUE, TRUE, FALSE, '', 1),
(1604, 1600, 'button', '删除岗位', 'perm.system.post.delete','system:post:delete', '',              '',          4, TRUE, TRUE, FALSE, '', 1);

-- 授权给标准租户套餐 (package_id = 1)
INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id BETWEEN 1600 AND 1699 AND platform_only = FALSE;
