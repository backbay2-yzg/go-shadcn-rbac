-- 000020 三方登录 / OIDC 账号绑定表（MySQL 8.0+）

CREATE TABLE sys_user_social (
    id         BIGINT       NOT NULL PRIMARY KEY,
    tenant_id  BIGINT       NOT NULL,
    user_id    BIGINT       NOT NULL,
    provider   VARCHAR(32)  NOT NULL,
    open_id    VARCHAR(191) NOT NULL,
    union_id   VARCHAR(191) NOT NULL DEFAULT '',
    nickname   VARCHAR(128) NOT NULL DEFAULT '',
    email      VARCHAR(191) NOT NULL DEFAULT '',
    avatar     VARCHAR(512) NOT NULL DEFAULT '',
    created_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_sys_user_social_open (tenant_id, provider, open_id),
    KEY idx_sys_user_social_user (tenant_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
