# 5.3 React 19 前端开发实战手册

> **一句话看懂**：写本项目的前端页面不需要从零手搓表格、分页、筛选栏和校验表单——直接拼装 `src/components/pro/` 里的 **10 个企业级 Pro 组件** + **6 个自定义 Hooks**，记住本篇总结的 **5 条高频避坑规则**，一个高颜值、带权限、带双语的 CRUD 页面半小时就能搞定！

- **对应前端规则文件**：`web/AGENTS.md`

---

## 1. 10 个 Pro 通用组件速查表

::: warning 导入避坑：没有 `pro/index.ts` 桶文件！
`src/components/pro/` 下故意不放汇总 `index.ts`，必须精确导入到具体文件（如 `import { DataTable } from '@/components/pro/data-table'`），这样 Vite 打包 Tree-Shaking 最干净。
:::

| 文件 (`@/components/pro/<文件>`) | 导出组件 / 类型 | 大白话用途 |
| :--- | :--- | :--- |
| `page-header.tsx` | `PageHeader`, `FilterBar`, `StatusFilterSelect` | 页面顶部标题+主操作按钮区、筛选查询栏、标准状态下拉 |
| `data-table.tsx` | `DataTable`, `TablePagination`, `type Column`, `type PaginationProps` | 自研核心表格！传 `getChildren` 与 `defaultExpandDepth` 原生变身**树形表格**（未使用 `@tanstack/react-table`） |
| `dialogs.tsx` | `FormDialog`, `ConfirmButton` | 带加载态的表单弹窗、二次确认气泡按钮（删数据时超好用） |
| `badges.tsx` | `StatusBadge`, `DictBadge` | 启用/停用徽章、自动查字典并渲染颜色与双语的标签徽章 |
| `form-fields.tsx` | `TextField`, `NumberField`, `PasswordField`, `TextareaField`, `SelectField`, `StatusField`, `SwitchField`, `TreeSelectField`, `MultiSelectField`, `IconField` | **10 个开箱即用的 React Hook Form 字段组件**（注意：数字枚举下拉给 `SelectField` 传 `numeric`） |
| `checkbox-tree.tsx` | `CheckboxTree`, `type CheckNode` | 父子级联多选树（角色分配权限、套餐分配权限、自定义部门） |
| `tree-select.tsx` | `TreeSelect`, `type TreeOption` | 单选树下拉（选上级部门/上级菜单，`allowRoot` 根节点值为 `'0'`） |
| `multi-select.tsx` | `MultiSelect`, `type SelectOption` | 多选下拉标签框（给用户选多个角色、多个岗位） |
| `icon-picker.tsx` | `IconPicker`, `DynamicIcon` | Lucide 图标可视化选择器与按名动态渲染器 |
| `tree-utils.ts` | `deptToOptions`, `deptToCheckNodes`, `permToCheckNodes` | 把后端返回的部门/权限树一键转成组件所需数据格式 |

---

## 2. 6 个核心 Hooks 导入速查（注意默认导出 vs 具名导出！）

新手最常报错的原因就是把 `default` 导入写成了 `{}` 具名导入，记住下面这个清单：

```ts
// 1. 唯一一个是【默认导出】！
import useDialogState from '@/hooks/use-dialog-state'

// 2~6. 其余 5 个全都是【具名导出】！
import { useListQuery } from '@/hooks/use-list-query'           // 统一管理 page/pageSize/筛选参数
import { useDict } from '@/hooks/use-dict'                      // 租户隔离缓存查字典
import { usePermission } from '@/hooks/use-permission'          // JS 逻辑里判断有无某权限码
import { usePublicConfig, useFeature } from '@/hooks/use-public-config' // 读公开配置与功能开关
import { useIsMobile } from '@/hooks/use-mobile'                // 响应式移动端判断
```

---

## 3. 前端 5 条高频避坑红线

### 红线 ①：Radix `<SelectItem>` 严禁 `value=""`（空字符串）！
shadcn/ui 底层基于 Radix UI，给下拉选项传 `value=""` 运行时会直接抛异常白屏！
- `FilterBar` 里筛选“全部”统一用 **`'all'`**；
- 表单里表示“不选 / 无”用哨兵值 **`'__none__'`**（树形根节点用 `'0'`），提交前再转换回 `undefined` 或 `''`。

### 红线 ②：表单提交 `useMutation` 必须配 `silent: true` + `handleServerError`
```ts
const saveMutation = useMutation({
  mutationFn: (values: FormValues) => ticketApi.createTicket(values),
  meta: { silent: true }, // 关掉全局重复 Toast！
  onSuccess: () => {
    toast.success(t('common.saveSuccess'))
    queryClient.invalidateQueries({ queryKey: ['tickets'] })
    onOpenChange(false)
  },
  onError: (err) => handleServerError(err, form), // 40000 字段校验错自动标红到对应表单项！
})
```

### 红线 ③：所有页面实现与路由文件分离
- 完整业务代码写在 `web/src/features/<domain>/<module>/index.tsx`，外层包 `<Main>`（`@/components/layout/main`）；
- `web/src/routes/_authenticated/<domain>/<module>.tsx` 只放 5 行极简路由壳，改完务必运行 **`pnpm gen:routes`** 刷新 `routeTree.gen.ts`；
- 别忘了确保 `sys_permission` 里有完全一致的 `path`，否则连 `super_admin` 也会被 403 守卫拦截！

### 红线 ④：双语、按钮权限、图标与格式化工具规范
- 写操作和敏感按钮统一包 `<Can perm="biz:ticket:create">...</Can>`；
- 新菜单图标必须在 `web/src/lib/icons.ts` 的 `iconRegistry` 里注册；
- 所有文案走 `useTranslation()` 同步写入 `zh-CN.ts` 与 `en-US.ts`；菜单/字典名优先用 `translateMenu` / `translateDict`；
- 时间、数字、字节大小、剪贴板统一走 `@/lib/format`（`formatDateTime`/`formatNumber`/`formatBytes`/`copyToClipboard`/`toDateInputValue`/`endOfDayToUTCISO`）；安全下载统一走 `@/lib/download.ts`。

### 红线 ⑤：严格 ESLint 约束（CI 必检）
- 类型导入必须写 `import type { Foo } from '...'` 或 `import { type Foo } from '...'`；
- 严禁遗留 `console.log`（`no-console: 'error'`）；
- 严禁重复 import；未使用参数加下划线 `_` 前缀；
- 提交前跑一遍 `pnpm build && pnpm lint && pnpm format:check` 保平安！

---

## 延伸阅读与权威参考

- **Zod v4 表单校验文档**：[Zod Official Documentation](https://zod.dev/)
- **React Hook Form 文档**：[React Hook Form Official Docs](https://react-hook-form.com/)
- **Tailwind CSS v4 文档**：[Tailwind CSS Docs](https://tailwindcss.com/docs)

前端趁手了，下一篇我们看 Go 后端开发必备速查表与避坑指南：[5.4 Go 后端开发实战手册](/development/04-backend-dev-guide)。
