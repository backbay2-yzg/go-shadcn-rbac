-- 000020 三方登录 / OIDC 账号绑定表（PostgreSQL）

CREATE TABLE sys_user_social (
    id         BIGINT       PRIMARY KEY,
    tenant_id  BIGINT       NOT NULL,
    user_id    BIGINT       NOT NULL,
    provider   VARCHAR(32)  NOT NULL,
    open_id    VARCHAR(191) NOT NULL,
    union_id   VARCHAR(191) NOT NULL DEFAULT '',
    nickname   VARCHAR(128) NOT NULL DEFAULT '',
    email      VARCHAR(191) NOT NULL DEFAULT '',
    avatar     VARCHAR(512) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_sys_user_social_open ON sys_user_social (tenant_id, provider, open_id);
CREATE INDEX idx_sys_user_social_user ON sys_user_social (tenant_id, user_id);
