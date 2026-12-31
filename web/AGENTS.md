# web/AGENTS.md — 前端专项规则

本文件约束 `web/`（React 19 + Vite + TanStack Router + TanStack Query + shadcn/ui）的开发细节。全局铁律见根目录 [AGENTS.md](../AGENTS.md)。

## 1. 接口类型唯一真相链路

严禁手写后端 DTO 接口字段！所有接口变更必须严格走以下 3 步：
1. 修改 `contracts/openapi.yaml` 后运行 `pnpm gen:api`，生成 `src/api/schema.d.ts`（禁止手改该文件）。
2. 在 `src/api/types.ts` 中基于 `components['schemas']` 导出类型别名（**只做类型别名，不手写业务字段**）。
3. 在 `src/api/index.ts` 按 OpenAPI `tag` 分组（如 `userApi`、`roleApi`）封装 `api.get/post/put/delete`，**方法名必须与契约 `operationId` 一致**（`health` 不封装；`refreshToken` 已由 `src/api/client.ts` 在收到 `40101` 时自动单飞刷新并重放请求）。

## 2. Pro 组件清单与导入规范（无 Barrel `index.ts`）

`src/components/pro/` 下共 **10 个模块文件（9 个 `.tsx` + `tree-utils.ts`），没有 `pro/index.ts` 桶文件**，必须精确导入到具体文件 `@/components/pro/<file>`：
- `page-header.tsx`：`PageHeader`、`FilterBar`、`StatusFilterSelect`
- `data-table.tsx`：`DataTable`、`TablePagination`、`type Column`、`type PaginationProps`（项目自研表格，通过 `getChildren` 与 `defaultExpandDepth` 原生支持树形表格，**未使用** `@tanstack/react-table`）
- `dialogs.tsx`：`FormDialog`、`ConfirmButton`
- `badges.tsx`：`StatusBadge`、`DictBadge`
- `form-fields.tsx`（10 个 RHF 字段组件）：`TextField`、`NumberField`、`PasswordField`、`TextareaField`、`SelectField`（数字枚举需传 `numeric`）、`StatusField`、`SwitchField`、`TreeSelectField`、`MultiSelectField`、`IconField`
- `checkbox-tree.tsx`：`CheckboxTree`、`type CheckNode`
- `tree-select.tsx`：`TreeSelect`、`type TreeOption`（`allowRoot` 根节点值为 `'0'`）
- `multi-select.tsx`：`MultiSelect`、`type SelectOption`
- `icon-picker.tsx`：`IconPicker`、`DynamicIcon`
- `tree-utils.ts`：`deptToOptions`、`deptToCheckNodes`、`permToCheckNodes`

## 3. 自定义 Hooks 与导出方式避坑

`src/hooks/` 下 6 个 Hook 模块的**默认/具名导出方式不同**，导入时严禁混用：
- **默认导出（`default`）**：`import useDialogState from '@/hooks/use-dialog-state'`
- **具名导出（named）**：
  - `import { useListQuery } from '@/hooks/use-list-query'`（管理分页与筛选状态）
  - `import { useDict } from '@/hooks/use-dict'`（字典缓存查询）
  - `import { usePermission } from '@/hooks/use-permission'`（权限码判断）
  - `import { usePublicConfig, useFeature } from '@/hooks/use-public-config'`（公开配置与功能开关判断）
  - `import { useIsMobile } from '@/hooks/use-mobile'`（注意函数名为 `useIsMobile`）

## 4. 表单、Zod v4、Radix Select 与错误处理

- **表单栈**：仓库使用 **Zod v4**（`zod@^4.6.6`）+ `react-hook-form` + `@hookform/resolvers/zod`。
- **Radix `<SelectItem>` 禁空字符串**：Radix Select 严禁 `value=""`（运行时会直接报错）。`FilterBar` 筛选下拉的“全部”统一用 `'all'`；表单可选下拉的“无”使用 `'__none__'` 哨兵值（树形父节点根使用 `'0'`）并在提交时转换。
- **全局错误 Toast 与 `40000` 字段错误回填**：
  - `src/main.tsx` 中的 `QueryCache` 与 `MutationCache` 默认会自动 `toast.error` 所有失败请求。
  - 删除、状态切换等无表单 `useMutation` 无需重复写 `onError` toast。
  - **表单提交 `useMutation` 必须声明 `meta: { silent: true }` 并绑定 `onError: (e) => handleServerError(e, form)`**（来自 `@/lib/handle-server-error`），既避免重复弹窗，又自动将后端 `40000` 的 `FieldError[]` 精确映射回对应表单项。

## 5. 路由、403 守卫、多标签页与按钮权限

- **目录分离**：页面实现在 `src/features/<domain>/<module>/`（外层用 `@/components/layout/main` 的 `<Main>` 包裹）；`src/routes/_authenticated/<domain>/<module>.tsx` 只放极简 `createFileRoute` 包装壳。
- **403 路由守卫、受限态门控与标签页标题陷阱**：
  - `src/routes/_authenticated/route.tsx` 调用 `useAuthStore.getState().canAccess(location.pathname)`，并统一执行 `mustChangePwd`（`40303`）与 `mfaSetupRequired`（`40304`）守卫：任一为 `true` 时非 `/profile` 路径均强制重定向至 `/profile`（同时 `client.ts` 运行时收到 `40303`/`40304` 会触发重载并跳转 `/profile`；`ProfilePage`、`NoticeBell` 与 `<InboxSSEStream />` 均需在受限态门控非白名单请求防弹窗风暴）。
  - 除白名单 `PUBLIC_AUTHED_PATHS`（`'/'`、`'/profile'`、`'/embed'`）外，**任何新路由若在 `sys_permission` 中没有对应启用且 `type = 'menu'`、`path` 匹配（或匹配父菜单前缀 `menuPath + '/'`）的菜单记录，即使 `super_admin` 访问也会被重定向到 `/403`**，且多标签栏（`tabs-bar.tsx`）无法解析标签标题。
  - 新增或重命名路由文件后，必须运行 `pnpm gen:routes`（或 `pnpm build`）刷新 `src/routeTree.gen.ts`。
- **按钮权限、菜单图标、浏览器存储键与双语规范**：所有写操作/敏感按钮必须用 `<Can perm="domain:res:act">`（`@/components/auth/can`）包裹；新增菜单使用的 Lucide 图标必须在 `src/lib/icons.ts` 的 `iconRegistry` 中注册；**所有新页面与文案必须通过 `useTranslation()` 接入 `src/i18n/locales/{zh-CN,en-US}.ts` 双语词典**，菜单/字典展示优先用 `translateMenu` / `translateDict`；日期/数字/文件大小/剪贴板统一走 `@/lib/format`（HTML date input 使用 `toDateInputValue` 与 `endOfDayToUTCISO` 对齐有效时区，数值列使用 `formatNumber`，文件大小用 `formatBytes`，复制用 `copyToClipboard`）；安全文件下载统一走 `src/lib/download.ts`（内置 `isSafeDownloadUrl` 放行站内相对路径与 `http(s)`）；浏览器持久化键集中在 `localStorage`（`rbac.accessToken`、`rbac.refreshToken`、`rbac.lastTenantCode`、`rbac.sessionIdentity`、`rbac.locale`、`rbac.uiPrefs`）与 `sessionStorage`（`rbac.tabs`、`rbac.impersonate.returnTokens`、`rbac.oauth.redirect`、`rbac.oauth.provider`、`rbac.oauth.mode`）。

## 6. 严格 ESLint 约束与校验命令

- `eslint.config.js` 强制开启：`@typescript-eslint/consistent-type-imports: 'error'`（类型导入必须写 `import type` 或 `{ type X }`）、`no-console: 'error'`、`no-duplicate-imports: 'error'`，未使用参数需加 `_` 前缀。
- **校验命令**：
  ```bash
  pnpm gen:api          # 从 ../contracts/openapi.yaml 生成 src/api/schema.d.ts
  pnpm gen:routes       # 生成 TanStack Router 路由树
  pnpm build            # tsr generate && tsc -b && vite build
  pnpm lint             # ESLint 检查
  pnpm format:check     # Prettier 格式校验（CI 必跑；修复用 pnpm format）
  pnpm knip             # 死代码辅助巡检（仅核查本次新增文件/导出；基座预留组件与 schema.d.ts 会使退出码非 0，切勿误删基座预留导出）
  pnpm test             # Vitest Headless 浏览器测试（首次缺 Chromium 时先跑 pnpm test:browser:install）
  ```
