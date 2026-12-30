-- 000006 文件存储与存储配置 (MySQL 8.0+)

CREATE TABLE sys_storage_config (
    id          BIGINT       NOT NULL PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,
    driver      VARCHAR(16)  NOT NULL,
    is_default  TINYINT(1)   NOT NULL DEFAULT 0,
    config_json TEXT         NULL,
    status      SMALLINT     NOT NULL DEFAULT 1,
    remark      VARCHAR(255) NOT NULL DEFAULT '',
    created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at  BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_storage_config_name (name, deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_file (
    id            BIGINT       NOT NULL PRIMARY KEY,
    tenant_id     BIGINT       NOT NULL,
    storage_id    BIGINT       NOT NULL,
    driver        VARCHAR(16)  NOT NULL,
    object_key    VARCHAR(512) NOT NULL,
    original_name VARCHAR(255) NOT NULL,
    ext           VARCHAR(32)  NOT NULL DEFAULT '',
    mime_type     VARCHAR(128) NOT NULL DEFAULT '',
    size          BIGINT       NOT NULL DEFAULT 0,
    sha256        VARCHAR(64)  NOT NULL DEFAULT '',
    biz_type      VARCHAR(64)  NOT NULL DEFAULT 'general',
    dept_id       BIGINT       NOT NULL DEFAULT 0,
    created_by    BIGINT       NOT NULL DEFAULT 0,
    created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at    BIGINT       NOT NULL DEFAULT 0,
    KEY idx_file_tenant_created (tenant_id, created_at),
    KEY idx_file_biz            (tenant_id, biz_type),
    KEY idx_file_dept           (tenant_id, dept_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 默认本地存储配置
INSERT INTO sys_storage_config (id, name, driver, is_default, config_json, status, remark)
VALUES (1, 'Local Storage', 'local', TRUE, '{"basePath":"./uploads"}', 1, 'Default local filesystem storage');

-- 文件中心菜单与权限种子 (4000..4203)
INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(4000, 0,    'dir',    '文件中心', 'menu.files._self',         '',                    '/files',         'Folder',    40, TRUE, TRUE, FALSE, '', 1),
(4100, 4000, 'menu',   '文件管理', 'menu.files.list',          'files:file:list',     '/files/list',    'FileText',   1, TRUE, TRUE, FALSE, '', 1),
(4101, 4100, 'button', '上传文件', 'perm.files.file.upload',   'files:file:upload',   '',               '',           1, TRUE, TRUE, FALSE, '', 1),
(4102, 4100, 'button', '下载文件', 'perm.files.file.download', 'files:file:download', '',               '',           2, TRUE, TRUE, FALSE, '', 1),
(4103, 4100, 'button', '删除文件', 'perm.files.file.delete',   'files:file:delete',   '',               '',           3, TRUE, TRUE, FALSE, '', 1),
(4200, 4000, 'menu',   '存储配置', 'menu.files.storage',       'files:storage:list',  '/files/storage', 'HardDrive',  2, TRUE, TRUE, TRUE,  '', 1),
(4201, 4200, 'button', '新增存储', 'perm.files.storage.create','files:storage:create','',               '',           1, TRUE, TRUE, TRUE,  '', 1),
(4202, 4200, 'button', '修改存储', 'perm.files.storage.update','files:storage:update','',               '',           2, TRUE, TRUE, TRUE,  '', 1),
(4203, 4200, 'button', '删除存储', 'perm.files.storage.delete','files:storage:delete','',               '',           3, TRUE, TRUE, TRUE,  '', 1);

-- 授权给标准租户套餐 (package_id = 1)
INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id BETWEEN 4000 AND 4299 AND platform_only = FALSE;
