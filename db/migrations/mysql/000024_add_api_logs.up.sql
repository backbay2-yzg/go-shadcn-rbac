-- 000024 API 访问日志表、参数开关与菜单权限（MySQL 8.0+）

CREATE TABLE sys_api_log (
    id            BIGINT       NOT NULL PRIMARY KEY,
    tenant_id     BIGINT       NOT NULL,
    user_id       BIGINT       NOT NULL DEFAULT 0,
    username      VARCHAR(64)  NOT NULL DEFAULT '',
    method        VARCHAR(16)  NOT NULL,
    path          VARCHAR(255) NOT NULL,
    status_code   INT          NOT NULL,
    latency_ms    INT          NOT NULL DEFAULT 0,
    ip            VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent    VARCHAR(512) NOT NULL DEFAULT '',
    request_id    VARCHAR(64)  NOT NULL DEFAULT '',
    trace_id      VARCHAR(64)  NOT NULL DEFAULT '',
    error_message VARCHAR(512) NOT NULL DEFAULT '',
    created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_sys_api_log_tenant (tenant_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

INSERT INTO sys_config (id, config_key, name, config_value, value_type, group_name, overridable, public_visible, builtin, remark) VALUES
(15, 'audit.apiLog.enabled', '开启全量 API 访问日志', 'false', 'bool', 'audit', TRUE, FALSE, TRUE, '开启后记录含 GET 在内的 API 访问耗时与 TraceID');

INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(2700, 2000, 'menu', 'API 访问日志', 'menu.monitor.apiLogs', 'monitor:apiLog:list', '/monitor/api-logs', 'Activity', 7, TRUE, TRUE, FALSE, '', 1);

INSERT INTO sys_tenant_package_permission (package_id, permission_id)
SELECT 1, id FROM sys_permission WHERE id = 2700 AND platform_only = FALSE;
