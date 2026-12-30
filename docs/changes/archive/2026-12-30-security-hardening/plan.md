# 2.5 安全加固（限流 / IP 黑名单 / 并发会话策略）

- **Tier**: M
- **Status**: Archived
- **Created**: 2026-12-30
- **Affected Layers**: `db` / `backends/go`
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.2 2.5)

## 1. Goal

1. 新增 3 个内置安全参数（`security.ip.blacklist`、`security.ratelimit.rpm`、`security.session.maxConcurrent`），通过既有参数配置页实时生效且支持 Redis/进程内缓存共享。
2. 新增 `IPBlacklist`（支持精确 IP 与 CIDR 网段，返回 `40300`）与 `RateLimit`（按 IP 分钟窗口限流，返回 `42900` + `Retry-After`）中间件。
3. 登录时按 `security.session.maxConcurrent`（租户可覆盖）强制裁剪超出上限的最早会话，被挤下线的会话下次请求立即返回 `40102`。

## 2. Execution Checklist

- [x] 新增成对迁移 `000014_add_security_configs.{up,down}.sql`（PG + MySQL）
- [x] 实现 `middleware/security.go`（`IPBlacklist`, `RateLimit`）与 `security_test.go`
- [x] 实现 `session.EnforceMaxConcurrent` 并在 `auth.Login` 接入，注册中间件与 `i18n`
- [x] 编写集成测试 `TestSecurityHardening` 并通过 M 级验收与归档
