-- 000001 初始化表结构（PostgreSQL）
-- 约定：
--   * 主键为雪花 ID（BIGINT），JSON 输出为字符串
--   * deleted_at 为毫秒时间戳，0 表示未删除；唯一索引包含 deleted_at
--   * status: 1 启用 / 2 停用
--   * 带 tenant_id 的为租户表；其余为全局表

-- ============ 全局表 ============

CREATE TABLE sys_tenant_package (
    id          BIGINT       PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,
    status      SMALLINT     NOT NULL DEFAULT 1,
    remark      VARCHAR(255) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at  BIGINT       NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uk_tenant_package_name ON sys_tenant_package (name, deleted_at);

CREATE TABLE sys_tenant_package_permission (
    package_id     BIGINT NOT NULL,
    permission_id  BIGINT NOT NULL,
    PRIMARY KEY (package_id, permission_id)
);

CREATE TABLE sys_tenant (
    id             BIGINT       PRIMARY KEY,
    code           VARCHAR(64)  NOT NULL,
    name           VARCHAR(128) NOT NULL,
    package_id     BIGINT       NOT NULL DEFAULT 0,
    contact_name   VARCHAR(64)  NOT NULL DEFAULT '',
    contact_phone  VARCHAR(32)  NOT NULL DEFAULT '',
    status         SMALLINT     NOT NULL DEFAULT 1,
    expire_at      TIMESTAMPTZ  NULL,
    remark         VARCHAR(255) NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at     BIGINT       NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uk_tenant_code ON sys_tenant (code, deleted_at);

-- 菜单 / 按钮权限（全局定义，租户通过套餐获得子集）
CREATE TABLE sys_permission (
    id             BIGINT       PRIMARY KEY,
    parent_id      BIGINT       NOT NULL DEFAULT 0,
    type           VARCHAR(16)  NOT NULL,              -- dir | menu | button | link
    title          VARCHAR(64)  NOT NULL,
    code           VARCHAR(128) NOT NULL DEFAULT '',   -- 权限码，如 system:user:create
    path           VARCHAR(255) NOT NULL DEFAULT '',   -- 前端路由路径或外链地址
    icon           VARCHAR(64)  NOT NULL DEFAULT '',
    sort           INT          NOT NULL DEFAULT 0,
    visible        BOOLEAN      NOT NULL DEFAULT TRUE, -- 是否在侧边栏显示
    keep_alive     BOOLEAN      NOT NULL DEFAULT TRUE, -- 多标签页切换时是否保留状态
    platform_only  BOOLEAN      NOT NULL DEFAULT FALSE,-- 仅平台租户可见
    feature        VARCHAR(32)  NOT NULL DEFAULT '',   -- 依赖的功能开关，如 tenant
    status         SMALLINT     NOT NULL DEFAULT 1,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at     BIGINT       NOT NULL DEFAULT 0
);
CREATE INDEX idx_permission_parent ON sys_permission (parent_id);

CREATE TABLE sys_dict_type (
    id          BIGINT       PRIMARY KEY,
    code        VARCHAR(64)  NOT NULL,
    name        VARCHAR(64)  NOT NULL,
    status      SMALLINT     NOT NULL DEFAULT 1,
    remark      VARCHAR(255) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at  BIGINT       NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uk_dict_type_code ON sys_dict_type (code, deleted_at);

CREATE TABLE sys_dict_data (
    id          BIGINT       PRIMARY KEY,
    type_code   VARCHAR(64)  NOT NULL,
    label       VARCHAR(64)  NOT NULL,
    value       VARCHAR(64)  NOT NULL,
    tag_type    VARCHAR(32)  NOT NULL DEFAULT '',  -- 前端标签样式：default | secondary | destructive | outline ...
    sort        INT          NOT NULL DEFAULT 0,
    status      SMALLINT     NOT NULL DEFAULT 1,
    remark      VARCHAR(255) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at  BIGINT       NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uk_dict_data_value ON sys_dict_data (type_code, value, deleted_at);

-- ============ 租户表 ============

CREATE TABLE sys_dept (
    id          BIGINT       PRIMARY KEY,
    tenant_id   BIGINT       NOT NULL,
    parent_id   BIGINT       NOT NULL DEFAULT 0,
    ancestors   VARCHAR(512) NOT NULL DEFAULT '0',  -- 物化路径，如 0,100,101
    name        VARCHAR(64)  NOT NULL,
    sort        INT          NOT NULL DEFAULT 0,
    leader      VARCHAR(64)  NOT NULL DEFAULT '',
    phone       VARCHAR(32)  NOT NULL DEFAULT '',
    email       VARCHAR(128) NOT NULL DEFAULT '',
    status      SMALLINT     NOT NULL DEFAULT 1,
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at  BIGINT       NOT NULL DEFAULT 0
);
CREATE INDEX idx_dept_tenant_parent ON sys_dept (tenant_id, parent_id);

CREATE TABLE sys_user (
    id             BIGINT       PRIMARY KEY,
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
    last_login_at  TIMESTAMPTZ  NULL,
    last_login_ip  VARCHAR(64)  NOT NULL DEFAULT '',
    created_by     BIGINT       NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at     BIGINT       NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uk_user_username ON sys_user (tenant_id, username, deleted_at);
CREATE INDEX idx_user_dept ON sys_user (tenant_id, dept_id);

CREATE TABLE sys_role (
    id          BIGINT       PRIMARY KEY,
    tenant_id   BIGINT       NOT NULL,
    code        VARCHAR(64)  NOT NULL,
    name        VARCHAR(64)  NOT NULL,
    data_scope  VARCHAR(32)  NOT NULL DEFAULT 'all', -- all | dept_and_child | dept | self | custom
    sort        INT          NOT NULL DEFAULT 0,
    status      SMALLINT     NOT NULL DEFAULT 1,
    builtin     BOOLEAN      NOT NULL DEFAULT FALSE, -- 内置角色不可删除
    remark      VARCHAR(255) NOT NULL DEFAULT '',
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at  BIGINT       NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX uk_role_code ON sys_role (tenant_id, code, deleted_at);

CREATE TABLE sys_user_role (
    tenant_id  BIGINT NOT NULL,
    user_id    BIGINT NOT NULL,
    role_id    BIGINT NOT NULL,
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX idx_user_role_role ON sys_user_role (tenant_id, role_id);

CREATE TABLE sys_role_permission (
    tenant_id      BIGINT NOT NULL,
    role_id        BIGINT NOT NULL,
    permission_id  BIGINT NOT NULL,
    PRIMARY KEY (role_id, permission_id)
);
CREATE INDEX idx_role_permission_tenant ON sys_role_permission (tenant_id);

CREATE TABLE sys_role_dept (
    tenant_id  BIGINT NOT NULL,
    role_id    BIGINT NOT NULL,
    dept_id    BIGINT NOT NULL,
    PRIMARY KEY (role_id, dept_id)
);

CREATE TABLE sys_user_session (
    id                  BIGINT       PRIMARY KEY,
    tenant_id           BIGINT       NOT NULL,
    user_id             BIGINT       NOT NULL,
    username            VARCHAR(64)  NOT NULL DEFAULT '',
    refresh_token_hash  VARCHAR(128) NOT NULL,
    ip                  VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent          VARCHAR(512) NOT NULL DEFAULT '',
    expires_at          TIMESTAMPTZ  NOT NULL,
    revoked_at          TIMESTAMPTZ  NULL,
    last_active_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_session_refresh ON sys_user_session (refresh_token_hash);
CREATE INDEX idx_session_user ON sys_user_session (tenant_id, user_id);

CREATE TABLE sys_login_log (
    id          BIGINT       PRIMARY KEY,
    tenant_id   BIGINT       NOT NULL,
    user_id     BIGINT       NOT NULL DEFAULT 0,
    username    VARCHAR(64)  NOT NULL DEFAULT '',
    ip          VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent  VARCHAR(512) NOT NULL DEFAULT '',
    status      SMALLINT     NOT NULL,               -- 1 成功 / 2 失败
    message     VARCHAR(255) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX idx_login_log_tenant_time ON sys_login_log (tenant_id, created_at);

CREATE TABLE sys_operation_log (
    id             BIGINT       PRIMARY KEY,
    tenant_id      BIGINT       NOT NULL,
    user_id        BIGINT       NOT NULL DEFAULT 0,
    username       VARCHAR(64)  NOT NULL DEFAULT '',
    method         VARCHAR(10)  NOT NULL,
    path           VARCHAR(255) NOT NULL,
    operation      VARCHAR(128) NOT NULL DEFAULT '',  -- operationId
    permission     VARCHAR(128) NOT NULL DEFAULT '',
    status_code    INT          NOT NULL DEFAULT 0,
    biz_code       INT          NOT NULL DEFAULT 0,
    latency_ms     INT          NOT NULL DEFAULT 0,
    ip             VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent     VARCHAR(512) NOT NULL DEFAULT '',
    request_body   TEXT         NULL,
    error_message  VARCHAR(512) NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX idx_oper_log_tenant_time ON sys_operation_log (tenant_id, created_at);
