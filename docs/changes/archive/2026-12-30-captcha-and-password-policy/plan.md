# 1.2 登录验证码与密码策略

- **Tier**: M
- **Status**: Archived <!-- Active | Verified | Archived -->
- **Created**: 2026-12-30
- **Affected Layers**: `contracts` / `db` / `backends/go` / `web`
- **Roadmap Ref**: `docs/changes/2026-12-29-feature-parity-roadmap/proposal.md` (§6.1 1.2) & `docs/decisions.md` (D16)

## 1. Goal & Non-Goals

- **Goal**:
  1. 实现零外部依赖的图形验证码提供方 `CaptchaProvider`（内置 SVG 图形验证码 + 可选 Cloudflare Turnstile 驱动），支持 `off | afterFailures | always` 三种触发模式（读取 1.1 租户可覆盖参数 `security.captcha.mode` 与 `security.captcha.afterFailures`），新增 `GET /public/captcha` 与错误码 `40104`。
  2. 实现密码策略体系（读取 1.1 参数 `security.password.minLength` / `requireComplexity` / `maxAgeDays` / `historyCount`），在 `sys_user` 增加 `pwd_changed_at` 与 `must_change_pwd`，新增 `sys_user_password_history` 表防止历史密码复用；管理员重置密码后置 `must_change_pwd = true`，未改密前非白名单业务接口返回 `40303`，前端自动引导至个人中心改密。
- **Non-Goals**: 不做滑块/点选行为验证码（D16）。

## 2. Execution Checklist

- [x] Update `contracts/openapi.yaml` (`40104`, `40303`, `/public/captcha`, `LoginRequest`, `UserProfile`, `TokenPair`)
- [x] Add paired `000005_add_password_policy.{up,down}.sql` migrations
- [x] Implement Go `captcha`, `password policy`, `errs`, `i18n`, `auth`, `user`, `middleware`, `router`, unit & integration tests
- [x] Regenerate Web API types, update `client.ts`, login captcha UI, and forced password change banner/guard (zh-CN + en-US)
- [x] Pass M-tier verification gate (preflight, Go vet/unit/embedded PG, Web build/lint/test) and archive
