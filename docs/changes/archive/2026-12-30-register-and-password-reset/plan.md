# 3.3 注册 / 找回密码（M 级）实施计划

## 目标
提供受参数开关 `security.register.enabled` 控制的自助注册，以及基于邮箱/短信验证码的找回密码闭环，复用 3.2 `notify` 模板发送（零依赖 `console` 默认驱动）与 2.9 租户账号额度校验。

## 租户归属规则（回答路线图 §7.1）
- 单租户模式归属默认租户 `1`；多租户模式按 `host`（子域名）或显式 `tenantCode` 解析目标租户，并读取该租户生效的 `security.register.enabled` 开关，防止未开放注册的租户被跨租户注册。
- 自助注册用户仅分配租户内默认根部门与默认非管理员角色（绝不授予 `super_admin` / `tenant_admin`），同时受 2.9 `maxUsers` 额度与 1.2 密码策略约束。

## 变更清单
1. 契约 `contracts/openapi.yaml`：公开接口 `POST /auth/send-code`、`POST /auth/register`、`POST /auth/reset-password`。
2. Go 后端：`internal/module/auth/selfservice.go`、路由注册、`TestRegisterAndResetPassword` 集成测试。
3. 前端：`/sign-up`、`/forgot-password` 页面及 `/sign-in` 入口链接（中英双语）。
