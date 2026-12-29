-- 000001 初始化表结构（MySQL 8.0+），与 postgres/000001 保持一致

CREATE TABLE sys_tenant_package (
    id          BIGINT       NOT NULL PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,
    status      SMALLINT     NOT NULL DEFAULT 1,
    remark      VARCHAR(255) NOT NULL DEFAULT '',
    created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at  BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_tenant_package_name (name, deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_tenant_package_permission (
    package_id     BIGINT NOT NULL,
    permission_id  BIGINT NOT NULL,
    PRIMARY KEY (package_id, permission_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_tenant (
    id             BIGINT       NOT NULL PRIMARY KEY,
    code           VARCHAR(64)  NOT NULL,
    name           VARCHAR(128) NOT NULL,
    package_id     BIGINT       NOT NULL DEFAULT 0,
    contact_name   VARCHAR(64)  NOT NULL DEFAULT '',
    contact_phone  VARCHAR(32)  NOT NULL DEFAULT '',
    status         SMALLINT     NOT NULL DEFAULT 1,
    expire_at      DATETIME(3)  NULL,
    remark         VARCHAR(255) NOT NULL DEFAULT '',
    created_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at     BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_tenant_code (code, deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_permission (
    id             BIGINT       NOT NULL PRIMARY KEY,
    parent_id      BIGINT       NOT NULL DEFAULT 0,
    type           VARCHAR(16)  NOT NULL,
    title          VARCHAR(64)  NOT NULL,
    code           VARCHAR(128) NOT NULL DEFAULT '',
    path           VARCHAR(255) NOT NULL DEFAULT '',
    icon           VARCHAR(64)  NOT NULL DEFAULT '',
    sort           INT          NOT NULL DEFAULT 0,
    visible        TINYINT(1)   NOT NULL DEFAULT 1,
    keep_alive     TINYINT(1)   NOT NULL DEFAULT 1,
    platform_only  TINYINT(1)   NOT NULL DEFAULT 0,
    feature        VARCHAR(32)  NOT NULL DEFAULT '',
    status         SMALLINT     NOT NULL DEFAULT 1,
    created_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at     BIGINT       NOT NULL DEFAULT 0,
    KEY idx_permission_parent (parent_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_dict_type (
    id          BIGINT       NOT NULL PRIMARY KEY,
    code        VARCHAR(64)  NOT NULL,
    name        VARCHAR(64)  NOT NULL,
    status      SMALLINT     NOT NULL DEFAULT 1,
    remark      VARCHAR(255) NOT NULL DEFAULT '',
    created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at  BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_dict_type_code (code, deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_dict_data (
    id          BIGINT       NOT NULL PRIMARY KEY,
    type_code   VARCHAR(64)  NOT NULL,
    label       VARCHAR(64)  NOT NULL,
    value       VARCHAR(64)  NOT NULL,
    tag_type    VARCHAR(32)  NOT NULL DEFAULT '',
    sort        INT          NOT NULL DEFAULT 0,
    status      SMALLINT     NOT NULL DEFAULT 1,
    remark      VARCHAR(255) NOT NULL DEFAULT '',
    created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at  BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_dict_data_value (type_code, value, deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_dept (
    id          BIGINT       NOT NULL PRIMARY KEY,
    tenant_id   BIGINT       NOT NULL,
    parent_id   BIGINT       NOT NULL DEFAULT 0,
    ancestors   VARCHAR(512) NOT NULL DEFAULT '0',
    name        VARCHAR(64)  NOT NULL,
    sort        INT          NOT NULL DEFAULT 0,
    leader      VARCHAR(64)  NOT NULL DEFAULT '',
    phone       VARCHAR(32)  NOT NULL DEFAULT '',
    email       VARCHAR(128) NOT NULL DEFAULT '',
    status      SMALLINT     NOT NULL DEFAULT 1,
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at  BIGINT       NOT NULL DEFAULT 0,
    KEY idx_dept_tenant_parent (tenant_id, parent_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_user (
    id             BIGINT       NOT NULL PRIMARY KEY,
    tenant_id      BIGINT       NOT NULL,
    dept_id        BIGINT       NOT NULL DEFAULT 0,
    username       VARCHAR(64)  NOT NULL,
    password_hash  VARCHAR(255) NOT NULL,
    nickname       VARCHAR(64)  NOT NULL DEFAULT '',
    email          VARCHAR(128) NOT NULL DEFAULT '',
    phone          VARCHAR(32)  NOT NULL DEFAULT '',
    avatar         VARCHAR(512) NOT NULL DEFAULT '',
    gender         SMALLINT     NOT NULL DEFAULT 0,
    status         SMALLINT     NOT NULL DEFAULT 1,
    remark         VARCHAR(255) NOT NULL DEFAULT '',
    last_login_at  DATETIME(3)  NULL,
    last_login_ip  VARCHAR(64)  NOT NULL DEFAULT '',
    created_by     BIGINT       NOT NULL DEFAULT 0,
    created_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at     BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_user_username (tenant_id, username, deleted_at),
    KEY idx_user_dept (tenant_id, dept_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_role (
    id          BIGINT       NOT NULL PRIMARY KEY,
    tenant_id   BIGINT       NOT NULL,
    code        VARCHAR(64)  NOT NULL,
    name        VARCHAR(64)  NOT NULL,
    data_scope  VARCHAR(32)  NOT NULL DEFAULT 'all',
    sort        INT          NOT NULL DEFAULT 0,
    status      SMALLINT     NOT NULL DEFAULT 1,
    builtin     TINYINT(1)   NOT NULL DEFAULT 0,
    remark      VARCHAR(255) NOT NULL DEFAULT '',
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at  BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_role_code (tenant_id, code, deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_user_role (
    tenant_id  BIGINT NOT NULL,
    user_id    BIGINT NOT NULL,
    role_id    BIGINT NOT NULL,
    PRIMARY KEY (user_id, role_id),
    KEY idx_user_role_role (tenant_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_role_permission (
    tenant_id      BIGINT NOT NULL,
    role_id        BIGINT NOT NULL,
    permission_id  BIGINT NOT NULL,
    PRIMARY KEY (role_id, permission_id),
    KEY idx_role_permission_tenant (tenant_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_role_dept (
    tenant_id  BIGINT NOT NULL,
    role_id    BIGINT NOT NULL,
    dept_id    BIGINT NOT NULL,
    PRIMARY KEY (role_id, dept_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_user_session (
    id                  BIGINT       NOT NULL PRIMARY KEY,
    tenant_id           BIGINT       NOT NULL,
    user_id             BIGINT       NOT NULL,
    username            VARCHAR(64)  NOT NULL DEFAULT '',
    refresh_token_hash  VARCHAR(128) NOT NULL,
    ip                  VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent          VARCHAR(512) NOT NULL DEFAULT '',
    expires_at          DATETIME(3)  NOT NULL,
    revoked_at          DATETIME(3)  NULL,
    last_active_at      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    created_at          DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_session_refresh (refresh_token_hash),
    KEY idx_session_user (tenant_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_login_log (
    id          BIGINT       NOT NULL PRIMARY KEY,
    tenant_id   BIGINT       NOT NULL,
    user_id     BIGINT       NOT NULL DEFAULT 0,
    username    VARCHAR(64)  NOT NULL DEFAULT '',
    ip          VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent  VARCHAR(512) NOT NULL DEFAULT '',
    status      SMALLINT     NOT NULL,
    message     VARCHAR(255) NOT NULL DEFAULT '',
    created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_login_log_tenant_time (tenant_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_operation_log (
    id             BIGINT       NOT NULL PRIMARY KEY,
    tenant_id      BIGINT       NOT NULL,
    user_id        BIGINT       NOT NULL DEFAULT 0,
    username       VARCHAR(64)  NOT NULL DEFAULT '',
    method         VARCHAR(10)  NOT NULL,
    path           VARCHAR(255) NOT NULL,
    operation      VARCHAR(128) NOT NULL DEFAULT '',
    permission     VARCHAR(128) NOT NULL DEFAULT '',
    status_code    INT          NOT NULL DEFAULT 0,
    biz_code       INT          NOT NULL DEFAULT 0,
    latency_ms     INT          NOT NULL DEFAULT 0,
    ip             VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent     VARCHAR(512) NOT NULL DEFAULT '',
    request_body   TEXT         NULL,
    error_message  VARCHAR(512) NOT NULL DEFAULT '',
    created_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_oper_log_tenant_time (tenant_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
