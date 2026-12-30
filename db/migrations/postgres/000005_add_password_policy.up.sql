-- 000005 密码策略：密码修改时间、强制改密标记与密码历史表 (PostgreSQL)

ALTER TABLE sys_user ADD COLUMN pwd_changed_at TIMESTAMPTZ NULL;
ALTER TABLE sys_user ADD COLUMN must_change_pwd BOOLEAN NOT NULL DEFAULT FALSE;
CREATE INDEX idx_user_tenant_email ON sys_user (tenant_id, email, deleted_at);
CREATE INDEX idx_user_tenant_phone ON sys_user (tenant_id, phone, deleted_at);

CREATE TABLE sys_user_password_history (
    id            BIGINT       PRIMARY KEY,
    tenant_id     BIGINT       NOT NULL,
    user_id       BIGINT       NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX idx_pwd_history_user ON sys_user_password_history (tenant_id, user_id, created_at);
