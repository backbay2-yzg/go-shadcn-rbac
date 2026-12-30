# 3.4 三方登录 / OIDC 任务清单

- [x] 演进 `contracts/openapi.yaml` 新增 `social` 公开授权/回调与个人绑定管理接口
- [x] 新增双库迁移 `000020_add_user_social.{up,down}.sql`（`sys_user_social`）
- [x] 实现配置扩展、`internal/pkg/oauth/`（OIDC + GitHub + PKCE）、`internal/module/social/` 与离线 mock IdP 集成测试 `TestSocialOIDC`
- [x] 实现前端登录页三方按钮、`/oauth/callback` 回调页与个人中心绑定卡片（中英双语），编写 `docs/specs/social.md`，全量验收并归档
