-- 000010 定时任务与执行日志 (MySQL 8.0+)

CREATE TABLE sys_job (
    id          BIGINT       NOT NULL PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,
    handler     VARCHAR(64)  NOT NULL,
    cron_expr   VARCHAR(64)  NOT NULL,
    param       VARCHAR(512) NOT NULL DEFAULT '',
    status      SMALLINT     NOT NULL DEFAULT 1,
    remark      VARCHAR(255) NOT NULL DEFAULT '',
    last_run_at DATETIME(3)  NULL,
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    deleted_at  BIGINT       NOT NULL DEFAULT 0,
    UNIQUE KEY uk_job_name (name, deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_job_log (
    id           BIGINT       NOT NULL PRIMARY KEY,
    job_id       BIGINT       NOT NULL,
    job_name     VARCHAR(64)  NOT NULL,
    handler      VARCHAR(64)  NOT NULL,
    param        VARCHAR(512) NOT NULL DEFAULT '',
    trigger_type VARCHAR(16)  NOT NULL DEFAULT 'cron',
    status       SMALLINT     NOT NULL DEFAULT 1,
    message      TEXT         NULL,
    duration_ms  INT          NOT NULL DEFAULT 0,
    started_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    finished_at  DATETIME(3)  NULL,
    KEY idx_job_log_job_started (job_id, started_at),
    KEY idx_job_log_started (started_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 内置系统运维任务
INSERT INTO sys_job (id, name, handler, cron_expr, param, status, remark) VALUES
(1, '审计日志过期清理', 'log.cleanup',     '0 2 * * *', '', 1, '按 audit.log.retentionDays 参数清理过期登录与操作日志'),
(2, '过期会话清理',     'session.cleanup', '0 3 * * *', '', 1, '清理已过期或已吊销的历史会话记录'),
(3, '过期租户自动停用', 'tenant.expire',   '5 0 * * *', '', 1, '自动停用到期租户并强制下线其活跃会话');

-- 定时任务菜单与权限 (2400..2405，平台专属 + 可选开关 job)
INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
(2400, 2000, 'menu',   '定时任务', 'menu.monitor.jobs',      'monitor:job:list',   '/monitor/jobs', 'Calendar', 4, TRUE, TRUE, TRUE, 'job', 1),
(2401, 2400, 'button', '新增任务', 'perm.monitor.job.create','monitor:job:create', '',              '',         1, TRUE, TRUE, TRUE, 'job', 1),
(2402, 2400, 'button', '修改任务', 'perm.monitor.job.update','monitor:job:update', '',              '',         2, TRUE, TRUE, TRUE, 'job', 1),
(2403, 2400, 'button', '删除任务', 'perm.monitor.job.delete','monitor:job:delete', '',              '',         3, TRUE, TRUE, TRUE, 'job', 1),
(2404, 2400, 'button', '立即执行', 'perm.monitor.job.run',   'monitor:job:run',    '',              '',         4, TRUE, TRUE, TRUE, 'job', 1),
(2405, 2400, 'button', '执行日志', 'perm.monitor.job.log',   'monitor:job:log',    '',              '',         5, TRUE, TRUE, TRUE, 'job', 1);
