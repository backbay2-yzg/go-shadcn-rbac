# Technical Design: 0.2 i18n 基础设施

## 1. API Contract (`contracts/openapi.yaml`)

不新增路径，仅增量扩展以下既有 Schema：

| Schema | 新增字段 | 说明 |
| :--- | :--- | :--- |
| `PublicConfig` | `defaultLocale: string`, `supportedLocales: string[]` | 必选；默认 `"zh-CN"`，`["zh-CN", "en-US"]` |
| `MenuItem` | `i18nKey: string` | 必选；用于侧边栏、面包屑、标签页与命令搜索本地化 |
| `Permission` / `PermissionSave` | `i18nKey: string`（响应必选，请求可选 `maxLength: 128`） | 菜单/按钮国际化键 |
| `DictData` / `DictDataSave` / `DictOption` | `i18nKey: string`（响应必选，请求可选 `maxLength: 128`） | 字典标签国际化键 |
| `UserProfile` / `User` | `locale: string`, `timezone: string` | 必选；空字符串表示跟随默认 |
| `UpdateProfileRequest` / `UserUpdate` | `locale?: string`（`enum: ['', 'zh-CN', 'en-US']`）, `timezone?: string`（`maxLength: 64`） | 个人中心与用户管理可维护 |

- **New `x-error-codes`**: None。

## 2. Database & Seed Design (`db/migrations/{postgres,mysql}/000003_add_i18n`)

### Up Migration (`000003_add_i18n.up.sql`，PG 与 MySQL 语法一致)
1. `ALTER TABLE sys_permission ADD COLUMN i18n_key VARCHAR(128) NOT NULL DEFAULT '';`
2. `ALTER TABLE sys_dict_data ADD COLUMN i18n_key VARCHAR(128) NOT NULL DEFAULT '';`
3. `ALTER TABLE sys_user ADD COLUMN locale VARCHAR(16) NOT NULL DEFAULT '';`
4. `ALTER TABLE sys_user ADD COLUMN timezone VARCHAR(64) NOT NULL DEFAULT '';`
5. 为初始 41 条 `sys_permission`（`1000..3204`）回填标准 `i18n_key`（如 `menu.system`、`menu.system.users`、`perm.system.user.query` 等）；为初始 12 条 `sys_dict_data`（`1..12`）回填标准 `i18n_key`（如 `dict.sys_common_status.1`、`dict.sys_user_gender.1`、`dict.sys_data_scope.all` 等）。

### Down Migration (`000003_add_i18n.down.sql`，PG 与 MySQL 语法一致)
```sql
ALTER TABLE sys_user DROP COLUMN timezone;
ALTER TABLE sys_user DROP COLUMN locale;
ALTER TABLE sys_dict_data DROP COLUMN i18n_key;
ALTER TABLE sys_permission DROP COLUMN i18n_key;
```

## 3. Go Backend Design (`backends/go/`)

1. **`internal/pkg/ctxkit/ctxkit.go`**：新增 `WithLocale(ctx, locale)` 与 `Locale(ctx)`（默认 `"zh-CN"`）。
2. **`internal/pkg/i18n/i18n.go`**：
   - `DefaultLocale = "zh-CN"`，`SupportedLocales = []string{"zh-CN", "en-US"}`。
   - `ParseAcceptLanguage(header string) string`：按权重 `q` 与前缀匹配（`en*` → `en-US`，`zh*` → `zh-CN`，默认 `zh-CN`）。
   - `TranslateMessage(locale, msg string) string`：当 `locale == "en-US"` 时，对预定义错误、字段错误、资源不存在（`"%s不存在"`）、唯一冲突（`"%s %s 已存在"`）、动态计数（`"角色已分配给 %d 个用户，不能删除"`、`"登录失败次数过多，请 %d 分钟后再试"` 等）及全部业务提示做精确翻译；`zh-CN` 直接原样返回。
   - `TranslateValidation(locale, tag, param string, isString bool) string`：返回中英文校验提示。
3. **`internal/middleware/middleware.go` + `internal/router/router.go`**：
   - 新增 `middleware.Locale()`，挂载在全局中间件链 `RequestID -> Locale -> Recovery -> Logger -> CORS` 中，解析 `Accept-Language` 写入 `ctx` 并设置响应头 `Content-Language`。
4. **`internal/pkg/validate/validate.go`**：
   - `BindJSON` / `BindQuery` 从 `ctxkit.Locale(c.Request.Context())` 取语言并输出对应语言的校验提示。
   - 新增 `phone` 自定义校验标签（兼容 E.164 及常见国际格式 `^[+]?[0-9\s().-]{6,24}$`，且包含 6..20 位数字，空字符串放行，禁止写死中国大陆号段）；在 `user`、`auth`、`dept`、`tenant` 的 phone 字段挂载 `omitempty,phone,max=32`。
   - 新增 `locale` 自定义校验标签（允许 `""` 或 `i18n.IsSupported(s)`）。
5. **`internal/pkg/resp/resp.go`**：
   - `Fail(c, err)` 依据 `ctxkit.Locale(c.Request.Context())` 本地化响应中的 `Message` 与 `Errors[i].Message`（服务端审计日志仍记录原始错误便于排查）。
6. **模型与业务模块**：
   - `model.Permission` 增加 `I18nKey`；`model.DictData` 增加 `I18nKey`；`model.User` 增加 `Locale`, `Timezone`。
   - 更新 `auth`（`Me`/`Menus`/`UpdateProfile`）、`permission`、`dict`、`user`、`public`（`PublicConfig` 返回 `DefaultLocale` / `SupportedLocales`）。

## 4. Frontend Design (`web/`)

1. **核心模块 `web/src/i18n/`**：
   - `index.ts`：初始化 `i18next` + `react-i18next`，支持 `zh-CN` 与 `en-US`；语言优先级 `localStorage('rbac.locale') > navigator.language > 'zh-CN'`；提供 `setAppLocale(locale)`（更新 `i18n.changeLanguage`、`localStorage`、`document.documentElement.lang`）、`getAppLocale()`、`translateMenu(title, i18nKey)`、`translateDict(label, i18nKey)`。
   - `locales/zh-CN.ts` 与 `locales/en-US.ts`：按模块组织（`common`、`nav`、`menu`、`perm`、`dict`、`auth`、`dashboard`、`profile`、`system`、`monitor`、`tenant`、`errors`、`validation`、`configDrawer`）。
2. **HTTP 与 Auth 集成**：
   - `web/src/api/client.ts`：请求拦截器注入 `Accept-Language: getAppLocale()`；网络超时/异常提示通过 `i18n.t(...)` 本地化。
   - `web/src/stores/auth-store.ts`：`load()` 成功后若 `me.user.locale` 非空且受支持，同步调用 `setAppLocale(me.user.locale)`。
3. **日期与数字格式化 `web/src/lib/format.ts`**：
   - `formatDateTime(value, opts?)`、`formatDate(value, opts?)`、`formatNumber(value)` 基于 `Intl.DateTimeFormat` / `Intl.NumberFormat` 使用当前 `getAppLocale()`（及用户 `timezone`）。
4. **UI 切换器与全量页面提取**：
   - 新增 `web/src/components/language-switch.tsx`，接入顶栏（`authenticated-layout.tsx`）与登录页（`auth-layout.tsx`）；登录态切换时若需持久化，在个人中心也可修改 `locale` 和 `timezone`。
   - 更新侧边栏、面包屑、多标签栏、命令面板、Pro 组件（`StatusBadge`、`DictBadge`、`DataTable`、`FormDialog`、`ConfirmButton`、`StatusField`、`TreeSelect`、`MultiSelect`、`IconPicker`、`CheckboxTree`）、以及全部业务页面（`auth`、`dashboard`、`profile`、`system/{users,roles,menus,depts,dicts}`、`monitor/{online,login-logs,operation-logs}`、`tenant/{tenants,packages}`、`errors/*`）。
   - 修复 `search-provider.test.tsx` 并新增 `i18n` 单测。
