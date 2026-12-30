-- 000014 安全加固内置参数：IP 黑名单、请求限流与并发会话上限 (MySQL 8.0+)

INSERT INTO sys_config (id, config_key, name, config_value, value_type, group_name, overridable, public_visible, builtin, remark) VALUES
(10, 'security.ip.blacklist',         'IP 黑名单',         '',  'string', 'security', FALSE, FALSE, TRUE, '逗号或换行分隔的 IP / CIDR 网段，命中时拒绝访问'),
(11, 'security.ratelimit.rpm',        '单 IP 每分钟限流',   '0', 'int',    'security', FALSE, FALSE, TRUE, '0 表示不限制；开启后由 Redis/缓存共享计数'),
(12, 'security.session.maxConcurrent','单用户最大并发会话', '0', 'int',    'security', TRUE,  FALSE, TRUE, '0 表示不限制；超出时自动踢出最早登录的会话');
