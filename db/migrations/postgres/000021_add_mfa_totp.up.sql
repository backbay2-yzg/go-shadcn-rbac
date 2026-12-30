-- 000021 MFA (TOTP) 绑定表、角色强制开关与管理员重置权限（PostgreSQL）

CREATE TABLE sys_user_mfa (
    user_id             BIGINT      PRIMARY KEY,
    tenant_id           BIGINT      NOT NULL,
    secret_enc          TEXT        NULL,
    recovery_codes_json TEXT        NULL,
    enabled             BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_sys_user_mfa_tenant ON sys_user_mfa (tenant_id, enabled);

ALTER TABLE sys_role ADD COLUMN require_mfa BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE sys_user_session ADD COLUMN impersonated BOOLEAN NOT NULL DEFAULT FALSE;

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(1109, 1100, 'button', '重置 MFA', 'perm.system.user.resetMfa', 'system:user:resetMfa', '', '', 9, TRUE, TRUE, FALSE, 'mfa', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id = 1109 AND platform_only = FALSE;
