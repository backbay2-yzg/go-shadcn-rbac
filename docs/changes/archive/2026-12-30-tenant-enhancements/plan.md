# 3.6 租户增强（M 级）实施计划

## 目标
1. 租户品牌定制：迁移 `000022` 预置可被租户覆盖的公开参数 `sys.app.logo` 与 `sys.login.subtitle`，登录页与侧边栏动态展示。
2. 平台管理员切换租户视角：`POST /tenant/tenants/{id}/impersonate`（仅平台租户管理员可用），为目标租户签发带 `[impersonated-by:<admin>]` 审计标记的会话令牌，前端提供横幅一键退出恢复平台会话。
3. 到期提醒任务：向 2.1 `job` 注册表注册 `tenant.expireRemind` 处理器，提前 7 天向即将到期租户的管理员发送 3.1 站内信提醒。
