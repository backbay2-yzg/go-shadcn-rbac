# 3.5 参数、字典与文件存储域（6 张表 ER 图）

> **一句话看懂**：这 6 张表构成了后台系统的三大“基础设施库”——**动态参数**（不用重启改配置）、**数据字典**（统一管所有下拉选项与状态标签）、**文件中心**（支持本地磁盘和云端对象存储）。它们共同遵循一套极优雅的多租户设计：**「平台全局兜底 + 租户按需覆盖」**。

---

## 1. 6 张表 ER 实体关系图

```mermaid
erDiagram
    sys_config {
        bigint id PK "雪花主键 (全局表)"
        varchar config_key UK "参数键 如 sys.app.name"
        varchar name "参数显示名"
        text config_value "全局默认值"
        varchar value_type "string / int / bool / json"
        varchar group_name "分组 如 security / brand"
        boolean overridable "是否允许租户覆盖"
        boolean public_visible "登录前公开接口是否可见"
        boolean builtin "系统内置保护"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_tenant_config {
        bigint id PK "雪花主键 (租户表)"
        bigint tenant_id UK "租户ID"
        varchar config_key UK "覆盖的参数键"
        text config_value "租户自定义覆盖值"
        bigint updated_by "最后修改人ID"
    }

    sys_dict_type {
        bigint id PK "雪花主键 (租户表)"
        bigint tenant_id UK "租户ID (1=平台默认)"
        varchar code UK "字典编码 如 sys_user_gender"
        varchar name "字典名称"
        boolean builtin "平台内置保护(不可删/不可覆盖)"
        boolean overridable "是否允许租户克隆覆盖"
        smallint status "1启用 2停用"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_dict_data {
        bigint id PK "雪花主键 (租户表)"
        bigint tenant_id UK "租户ID"
        varchar type_code UK,FK "所属字典编码"
        varchar label "中文标签"
        varchar i18n_key "国际化键 dict.code.val"
        varchar value UK "字典值"
        varchar tag_type "前端徽章颜色样式"
        int sort "排序"
        smallint status "1启用 2停用"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_storage_config {
        bigint id PK "雪花主键 (租户表)"
        bigint tenant_id UK "租户ID (1=平台默认)"
        varchar name UK "存储配置名"
        varchar driver "local(仅平台) / s3"
        boolean is_default "是否为当前租户默认存储"
        text config_json "AES-256-GCM密文JSON(含keyPrefix)"
        smallint status "1启用 2停用"
        bigint deleted_at UK "软删除毫秒"
    }

    sys_file {
        bigint id PK "雪花主键 (租户表)"
        bigint tenant_id "租户ID"
        bigint storage_id FK "上传时命中的存储配置ID"
        varchar driver "冗余记录 local / s3"
        varchar object_key "固化对象键(含keyPrefix)"
        varchar original_name "原始文件名"
        varchar ext "扩展名"
        varchar mime_type "真实嗅探MIME类型"
        bigint size "文件字节大小"
        varchar sha256 "内容SHA-256摘要"
        varchar biz_type "业务分类 general / avatar / notice"
        bigint dept_id "归属部门ID (DataScope)"
        bigint created_by "上传者ID (DataScope)"
        bigint deleted_at "软删除毫秒"
    }

    sys_config ||--o{ sys_tenant_config : "config_key 租户按需覆盖"
    sys_dict_type ||--o{ sys_dict_data : "同 tenant_id 下按 type_code 关联"
    sys_storage_config ||--o{ sys_file : "记录文件实际存放的驱动配置"
```

---

## 2. 三组表各自的「多租户覆盖」模型对比

为什么参数用了“1 全局 + 1 租户”两张表，而字典和存储直接把表全部租户化？这是精心权衡后的结果：

| 基础设施 | 表范围设计 | 租户怎么自定义？（大白话） |
| :--- | :--- | :--- |
| **动态参数** | `sys_config`（全局）+ `sys_tenant_config`（租户） | 参数的“定义说明书”（类型、是否公开、能否覆盖）全平台唯一，租户只往 `sys_tenant_config` 里写自己改了的值；删除覆盖行立刻恢复全局默认 |
| **数据字典** | `sys_dict_type` & `sys_dict_data`（均为租户表） | 平台租户 `1` 放内置系统枚举（如性别、状态）和默认业务字典；普通租户既可以建自己的业务字典，也可以一键把平台开放的字典**整组原子克隆**到本租户下随便改，删掉克隆后自动回退继承平台字典 |
| **文件存储** | `sys_storage_config` & `sys_file`（均为租户表） | 支持 **BYOS（Bring Your Own Storage，企业自带 S3 对象存储）**：大客户可配自己的阿里云 OSS / AWS S3 桶并加 `keyPrefix` 前缀，普通小客户不配就自动复用平台默认存储。更厉害的是：`sys_file` 记住了上传时的 `storage_id` 和固化 `object_key`，哪怕客户以后切换了新桶，老文件依然走双源解析无缝可读！ |

---

## 3. 6 张表核心约束与安全要点

- **`sys_config`**：严禁放密码和第三方 API 密钥（如 S3 SecretKey），仅放非敏感运行参数（内置 15 项种子，如验证码模式、密码策略、品牌 Logo、并发会话数）。
- **`sys_dict_type`**：内置 4 个系统字典（`sys_common_status`、`sys_user_gender`、`sys_data_scope`、`sys_login_status`）标记 `builtin = true, overridable = false`，防止误删导致系统页面崩溃。
- **`sys_storage_config`**：普通租户**禁止**配置 `driver = 'local'`（防止通过填 `/etc` 越权读宿主机磁盘），仅允许配置 `s3`；已有 `sys_file` 引用的存储禁止改 `driver`/`endpoint`/`bucket`（允许改 `keyPrefix`，只影响新上传）。
- **`sys_file`**：自带 `dept_id` 和 `created_by`，完整接入 **5 级 `DataScope`** 数据权限隔离。

---

## 延伸阅读与权威参考

- **AWS S3 对象存储与预签名 URL 原理**：[AWS S3 — Presigned URLs 官方文档](https://docs.aws.amazon.com/AmazonS3/latest/userguide/using-presigned-url.html)

接着看第五张 ER 图——驱动公告、实时站内信与邮件短信通道的 [3.6 消息公告与通知渠道域（6 张表）](/database/06-er-message-notify)。
