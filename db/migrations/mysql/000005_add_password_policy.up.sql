-- 000005 密码策略：密码修改时间、强制改密标记与密码历史表 (MySQL 8.0+)

ALTER TABLE sys_user ADD COLUMN pwd_changed_at DATETIME(3) NULL;
ALTER TABLE sys_user ADD COLUMN must_change_pwd TINYINT(1) NOT NULL DEFAULT 0;
CREATE INDEX idx_user_tenant_email ON sys_user (tenant_id, email, deleted_at);
CREATE INDEX idx_user_tenant_phone ON sys_user (tenant_id, phone, deleted_at);

CREATE TABLE sys_user_password_history (
    id            BIGINT       NOT NULL PRIMARY KEY,
    tenant_id     BIGINT       NOT NULL,
    user_id       BIGINT       NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_pwd_history_user (tenant_id, user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
