# 4.2 API 访问日志 + 可观测性（M 级）实施计划

## 目标
1. 迁移 `000024` 新增 `sys_api_log` 表、开关参数 `audit.apiLog.enabled`（默认 `false`，租户可覆盖）及菜单权限 `2700`（`/monitor/api-logs`，`monitor:apiLog:list`，已授权标准套餐 `package_id = 1`）。
2. W3C `traceparent` / `X-Trace-ID` 透传中间件：解析或生成 32 位十六进制 `traceId`，透传至 context、响应头 `X-Trace-ID`、结构化 `slog` 日志与 `sys_api_log`。
3. 零依赖 Prometheus 文本格式指标端点 `GET /metrics`（可通过 `observability.metricsEnabled` 控制，默认开启），暴露请求计数、耗时累计与 Go 运行时指标。
4. 新增工作台真实统计接口 `GET /dashboard/stats`（供 4.1 工作台展示实时统计卡片与 7 天登录趋势图）。
5. 前端新增 `/monitor/api-logs` 页面（中英双语）。
