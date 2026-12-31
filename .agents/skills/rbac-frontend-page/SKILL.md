---
name: rbac-frontend-page
description: >-
  Use this skill when building or updating frontend pages, CRUD tables, filter
  bars, form dialogs, tree or dictionary interactions, TanStack Router routes,
  <Can> button permissions, menu icons, or src/api/ client wrappers under web/.
  Do not use for backend Go implementation or SQL migrations (use
  rbac-contract-migration or rbac-new-module).
---

# Frontend Page & Pro Component Workflow (`web/`)

Follow this procedure when creating or updating UI features under `web/` (React 19 + Vite + TanStack Router + TanStack Query + Tailwind CSS v4 + shadcn/ui + Zod v4).

For exact prop signatures and import paths of all 10 `src/components/pro/*` modules (9 `.tsx` files + `tree-utils.ts`), custom hooks, `<Can>`, `Main`, and `src/lib/*` utilities, read [pro-components.md](./references/pro-components.md).

---

## Step 1: Load `web/AGENTS.md` & Sync the 3-Layer API Pipeline

1. **Load subdirectory rules on demand**: When CWD is the repository root, `web/AGENTS.md` is not preloaded automatically — read `web/AGENTS.md` if it is not already in context.
2. **Never hand-write DTO field definitions**: If an endpoint or field is missing from `contracts/openapi.yaml`, update the contract first using [rbac-contract-migration](../rbac-contract-migration/SKILL.md), then run the 3-step pipeline:
   - **Generate OpenAPI schema**:
     ```bash
     cd web && pnpm gen:api
     ```
     This regenerates `web/src/api/schema.d.ts` from `../contracts/openapi.yaml`. Never edit `schema.d.ts` manually.
   - **Export type aliases in `web/src/api/types.ts`**:
     Alias `components['schemas']` entries only (`export type Order = S['Order']`, `export type OrderSave = S['OrderSave']`). Do not write custom interfaces duplicating backend fields.
   - **Wrap operations in `web/src/api/index.ts`**:
     Group endpoints by OpenAPI tag (`export const orderApi = { ... }`) using `api.get` / `api.post` / `api.put` / `api.delete` from `./client`. **Every method name must match OpenAPI `operationId` 1:1**:
     ```ts
     export interface OrderQuery extends PageParams {
       keyword?: string
       status?: Status
     }
     export const orderApi = {
       listOrders: (q: OrderQuery) => api.get<PageResult<Order>>('/biz/orders', q),
       getOrder: (id: ID) => api.get<Order>(`/biz/orders/${id}`),
       createOrder: (body: OrderSave) => api.post<IdResult>('/biz/orders', body),
       updateOrder: (id: ID, body: OrderSave) => api.put<null>(`/biz/orders/${id}`, body),
       deleteOrder: (id: ID) => api.delete<null>(`/biz/orders/${id}`),
     }
     ```
     `api` automatically unwraps `Envelope<T>` to `T`, strips `''`/`undefined`/`null` query params, coordinates `40101` token refresh, and throws `ApiError` on failure.

---

## Step 2: Assemble List or Tree Pages (`src/features/<domain>/<module>/index.tsx`)

Keep business UI inside `web/src/features/<domain>/<module>/` (modeled after `web/src/features/system/roles/index.tsx` for paginated tables and `web/src/features/system/depts/index.tsx` for tree tables).

> **No Barrel Export**: `web/src/components/pro/` has **no `index.ts`**. Always import directly from `@/components/pro/<file>` (see [pro-components.md](./references/pro-components.md)).

### Canonical List Page Pattern

```tsx
import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { orderApi, type OrderQuery } from '@/api'
import type { Order, Status } from '@/api/types'
import { useListQuery } from '@/hooks/use-list-query'
import { formatDateTime } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { OrderFormDialog } from './order-form-dialog'

const QUERY_KEY = 'orders'

export function OrdersPage() {
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('all')
  // undefined = closed, null = create, Order = edit
  const [editing, setEditing] = useState<Order | null | undefined>(undefined)

  const list = useListQuery<OrderQuery, Order>(QUERY_KEY, orderApi.listOrders, {})
  const refresh = () => qc.invalidateQueries({ queryKey: [QUERY_KEY] })
  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
    })

  // Global MutationCache auto-toasts ApiError for standalone mutations
  const deleteMut = useMutation({
    mutationFn: orderApi.deleteOrder,
    onSuccess: () => {
      toast.success('已删除')
      void refresh()
    },
  })

  const columns: Column<Order>[] = [
    { key: 'orderNo', title: '订单号', render: (r) => <code className='text-xs'>{r.orderNo}</code> },
    { key: 'title', title: '标题' },
    { key: 'status', title: '状态', render: (r) => <StatusBadge status={r.status} /> },
    { key: 'createdAt', title: '创建时间', render: (r) => formatDateTime(r.createdAt) },
    {
      key: 'actions',
      title: '操作',
      className: 'text-end',
      render: (r) => (
        <div className='flex justify-end gap-1'>
          <Can perm='biz:order:update'>
            <Button variant='ghost' size='sm' onClick={() => setEditing(r)}>
              <Pencil /> 编辑
            </Button>
          </Can>
          <Can perm='biz:order:delete'>
            <ConfirmButton description={`确定删除「${r.title}」吗？`} onConfirm={() => deleteMut.mutateAsync(r.id)}>
              <Button variant='ghost' size='sm' className='text-destructive'>
                <Trash2 /> 删除
              </Button>
            </ConfirmButton>
          </Can>
        </div>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title='订单管理'
        description='管理业务订单记录'
        actions={
          <Can perm='biz:order:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus /> 新增订单
            </Button>
          </Can>
        }
      />
      <FilterBar>
        <Input
          placeholder='订单号 / 标题'
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-60'
        />
        <Select value={status} onValueChange={setStatus}>
          <SelectTrigger className='w-28'><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>全部状态</SelectItem>
            <SelectItem value='1'>启用</SelectItem>
            <SelectItem value='2'>停用</SelectItem>
          </SelectContent>
        </Select>
        <Button onClick={apply}><Search /> 查询</Button>
        <Button variant='outline' onClick={() => { setKeyword(''); setStatus('all'); list.search({}) }}>
          重置
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(r) => r.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />
      {editing !== undefined && (
        <OrderFormDialog
          order={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => { setEditing(undefined); void refresh() }}
        />
      )}
    </Main>
  )
}
```

### Key List & Filter Conventions

- **Custom `DataTable` (Not `@tanstack/react-table`)**: `DataTable` takes `columns: Column<T>[]`, `data`, `rowKey`, `loading`, `pagination`, and supports tree tables natively via `getChildren={(row) => row.children}` and `defaultExpandDepth`. Use `StatusBadge` / `DictBadge` (`@/components/pro/badges`) and `formatDateTime` (`@/lib/format`) in cell renderers.
- **Radix `<SelectItem>` Empty-String Ban**: Radix `<SelectItem value=''>` throws a runtime error. Always use `'all'` in filter selects (`status === 'all' ? undefined : ...`) and `'__none__'` (or `'0'` for root IDs) when a form `<SelectField>` needs a "none/empty" choice.
- **Conditional dialog mounting**: Mount `<EntityFormDialog>` only when `editing !== undefined` so `useForm({ defaultValues })` initializes fresh each time without stale state.

---

## Step 3: Build Form Dialogs (`<entity>-form-dialog.tsx`)

Follow `web/src/features/system/roles/role-form-dialog.tsx` and `users/user-form-dialog.tsx`:

1. **Zod v4 + `react-hook-form`**:
   - This repo uses **Zod v4** (`zod@^4.6.6` — use top-level validators like `z.email('...')` rather than deprecated v3 chains, and `schema.superRefine(...)` for create-only vs edit-only validation).
2. **`meta: { silent: true }` + `handleServerError(e, form)`**:
   - `QueryCache` and `MutationCache` in `src/main.tsx` automatically toast every `ApiError` **unless** `meta: { silent: true }` is set.
   - Form mutations **must** set `meta: { silent: true }` and `onError: (e) => handleServerError(e, form)` so `40000` `FieldError[]` items are mapped onto form fields via `form.setError(...)` and toasted exactly once:
   ```tsx
   const mutation = useMutation({
     meta: { silent: true },
     mutationFn: (v: FormValues) => {
       const body = { ...v, status: v.status as Status }
       return isEdit ? orderApi.updateOrder(order.id, body) : orderApi.createOrder(body)
     },
     onSuccess: () => {
       toast.success(isEdit ? '已保存' : '已创建')
       onSaved()
     },
     onError: (e) => handleServerError(e, form),
   })
   ```
3. **Pro Form Fields**: Use `TextField`, `NumberField`, `PasswordField`, `TextareaField`, `SelectField` (`numeric` for numeric values), `StatusField`, `SwitchField`, `TreeSelectField`, `MultiSelectField`, and `IconField` inside `<FormDialog formId='...'>` + `<Form {...form}><form id='...'>`.

---

## Step 4: Register Route, Prevent `/403` Redirects & Check Icons

1. **Thin route file**: Create `web/src/routes/_authenticated/<domain>/<module>.tsx` as a minimal wrapper:
   ```tsx
   import { createFileRoute } from '@tanstack/react-router'
   import { OrdersPage } from '@/features/biz/orders'

   export const Route = createFileRoute('/_authenticated/biz/orders')({
     component: OrdersPage,
   })
   ```
2. **403 Route Guard, Restricted-State Guard & Multi-Tab Bar Rule**:
   - `src/routes/_authenticated/route.tsx` enforces `useAuthStore.getState().canAccess(location.pathname)` and uniformly checks `mustChangePwd || mfaSetupRequired` (`40303` / `40304`): when either flag is `true`, any path other than `'/profile'` redirects to `'/profile'` (and restricted-state views gate non-whitelist requests to avoid toast storms).
   - Any path outside `PUBLIC_AUTHED_PATHS` (`['/', '/profile', '/embed']`) **redirects to `/403` (even for `super_admin`)** and fails to open a tab in `TabsBar` unless `sys_permission` contains an enabled `type = 'menu'` row whose `path` matches the route (e.g. `'/biz/orders'`) or parent prefix (`menu.path + '/'`).
   - Non-platform tenants also require that menu's ID in `sys_tenant_package_permission` (`package_id = 1`).
3. **Icon Registry (`web/src/lib/icons.ts`)**:
   - Sidebar menus and `IconPicker` resolve icons from `iconRegistry` in `web/src/lib/icons.ts` (avoiding full `lucide-react` barrel imports). Register any new menu icon name there.
4. **Regenerate route tree**:
   ```bash
   cd web && pnpm gen:routes
   ```

---

## Step 5: Satisfy Strict ESLint Rules & Verify

`web/eslint.config.js` enforces these hard errors (`pnpm lint` will fail if violated):
- **`@typescript-eslint/consistent-type-imports: 'error'`**: Always use `import type { Order }` or inline `import { orderApi, type OrderQuery }` (`fixStyle: 'inline-type-imports'`).
- **`no-duplicate-imports: 'error'`**: Never write two `import` statements from the same module path; combine runtime and `type` imports into one statement.
- **`no-console: 'error'`**: Remove all `console.*` calls.
- **`@typescript-eslint/no-unused-vars: 'error'`**: Prefix intentionally unused arguments or destructured bindings with `_`.

Run frontend verification:
```bash
cd web && pnpm build && pnpm lint
```
(`pnpm build` runs `tsr generate && tsc -b && vite build`.) If adding unit/component tests or refactoring exports, also run `pnpm knip` and `pnpm test` (headless Playwright Chromium; run `pnpm test:browser:install` once if Chromium is not installed), or invoke [rbac-verify](../rbac-verify/SKILL.md) for cross-stack verification.
