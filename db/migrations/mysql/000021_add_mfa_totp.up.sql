-- 000021 MFA (TOTP) 绑定表、角色强制开关与管理员重置权限（MySQL 8.0+）

CREATE TABLE sys_user_mfa (
    user_id             BIGINT      NOT NULL PRIMARY KEY,
    tenant_id           BIGINT      NOT NULL,
    secret_enc          TEXT        NULL,
    recovery_codes_json TEXT        NULL,
    enabled             TINYINT(1)  NOT NULL DEFAULT 0,
    created_at          DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at          DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_sys_user_mfa_tenant (tenant_id, enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

ALTER TABLE sys_role ADD COLUMN require_mfa TINYINT(1) NOT NULL DEFAULT 0;
ALTER TABLE sys_user_session ADD COLUMN impersonated TINYINT(1) NOT NULL DEFAULT 0;

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(1109, 1100, 'button', '重置 MFA', 'perm.system.user.resetMfa', 'system:user:resetMfa', '', '', 9, TRUE, TRUE, FALSE, 'mfa', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id = 1109 AND platform_only = FALSE;
