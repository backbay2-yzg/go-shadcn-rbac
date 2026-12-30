# 2.9 租户账号额度（M 级）实施计划

## 目标
为多租户套餐与租户实例增加账号数量上限（`maxUsers`，`0` 表示不限制），租户覆盖值（`> 0`）优先于套餐额度；在创建用户（含批量导入与后续自助注册）时严格校验，超限时返回 `40001` 业务错误。

## 变更清单
1. 契约 `contracts/openapi.yaml`：`TenantPackage` / `TenantPackageSave` / `Tenant` / `TenantUpdate` 新增 `maxUsers`，`Tenant` 另输出 `effectiveMaxUsers` 与 `userCount`。
2. 双库迁移 `000017_add_tenant_max_users.{up,down}.sql`：在 `sys_tenant_package`、`sys_tenant` 新增 `max_users INT NOT NULL DEFAULT 0`。
3. Go 后端：模型、租户与套餐 CRUD、`user.Service.Create` 额度校验 + `TestTenantMaxUsers` 内嵌 PG 集成测试。
4. 前端：租户与套餐表单/列表展示并编辑账号上限（中英双语）。
