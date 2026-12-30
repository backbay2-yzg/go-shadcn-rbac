# 3.7 展示脱敏（M 级）实施计划

## 目标
按权限码 `system:user:viewSensitive`（`1110`，默认授权标准套餐 `package_id = 1`）控制用户列表与详情中的手机号和邮箱展示：
- 拥有 `system:user:viewSensitive`、超级管理员或查看本人记录时返回明文；
- 否则返回脱敏值（兼容 E.164 国际电话号与通用邮箱格式）。
