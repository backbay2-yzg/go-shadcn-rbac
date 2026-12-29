# Frontend Pro Components, Hooks & Library Catalog

> **Import Rule**: `web/src/components/pro/` intentionally has **no `index.ts` barrel file**. Always import from the specific module path (e.g., `@/components/pro/data-table`, `@/components/pro/form-fields`).

---

## 1. `web/src/components/pro/` Inventory (10 Files)

### 1.1 `@/components/pro/page-header`
- **`PageHeader`**: `{ title: ReactNode; description?: ReactNode; actions?: ReactNode }`
  Top-of-page heading block with optional subtitle and right-aligned action buttons (wrap create buttons in `<Can perm='...'>`).
- **`FilterBar`**: `{ children: ReactNode; className?: string }`
  Flex-wrap horizontal toolbar (`gap-2`) for filter `<Input>`, `<Select>`, and Search/Reset `<Button>` controls.

### 1.2 `@/components/pro/data-table`
Custom lightweight server-paginated + tree-capable table (**does not use `@tanstack/react-table`**).
- **`DataTable<T>`**:
  - `columns: Column<T>[]`
  - `data: T[] | undefined`
  - `rowKey: (row: T) => string`
  - `loading?: boolean` (shows empty-state `'加载中…'` or translucent spinner overlay when refreshing existing rows)
  - `pagination?: PaginationProps` (omit for unpaginated/tree endpoints)
  - `emptyText?: string` (default `'暂无数据'`)
  - `getChildren?: (row: T) => T[] | undefined` (enables indented tree expand/collapse chevron in column 0)
  - `defaultExpandDepth?: number` (default `Infinity`, i.e., all levels expanded)
  - `className?: string`
- **`TablePagination`**: `PaginationProps` (page size selector `[10, 20, 50, 100]` + ellipsis page buttons; rendered automatically by `DataTable` when `pagination` is passed).
- **`type Column<T>`**: `{ key: string; title: ReactNode; render?: (row: T, index: number) => ReactNode; className?: string; width?: string }` (when `render` is omitted, reads `row[key]` and renders `'-'` for `undefined`/`null`/`''`).
- **`type PaginationProps`**: `{ page: number; pageSize: number; total: number; onChange: (page: number, pageSize: number) => void }`.

### 1.3 `@/components/pro/dialogs`
- **`FormDialog`**:
  - `open: boolean`
  - `onOpenChange: (open: boolean) => void`
  - `title: ReactNode`
  - `description?: ReactNode`
  - `formId: string` (links footer `<Button type='submit' form={formId}>` to inner `<form id={formId}>`)
  - `submitting?: boolean` (disables submit button & renders spinning `Loader2`)
  - `submitText?: string` (default `'保存'`)
  - `className?: string` (default max-width `sm:max-w-lg`; pass `'sm:max-w-2xl'` for wide 2-column forms)
  - `children: ReactNode` (scrollable body `max-h-[65vh]`)
- **`ConfirmButton`**:
  - `title?: ReactNode` (default `'确认操作'`)
  - `description: ReactNode`
  - `onConfirm: () => void | Promise<unknown>`
  - `destructive?: boolean` (default `true`, styles confirm button with `destructive` variant)
  - `children: ReactNode` (wrapped via `AlertDialogTrigger asChild`)

### 1.4 `@/components/pro/badges`
- **`StatusBadge`**: `{ status: number }` — renders `'启用'` (`default` badge) when `status === 1`, else `'停用'` (`destructive` badge).
- **`DictBadge`**: `{ type: string; value: string | number }` — resolves `useDict(type)`, matches `String(value)`, and renders `<Badge variant={opt.tagType}>` (`default | secondary | destructive | outline`) or plain `<span>` fallback.

### 1.5 `@/components/pro/form-fields` (10 `react-hook-form` Field Components)
All fields share `BaseProps<T extends FieldValues>`:
`{ control: Control<T>; name: FieldPath<T>; label: ReactNode; description?: ReactNode; required?: boolean; className?: string }` (`StatusField` makes `label` optional, defaulting to `'状态'`).

| Component | Extra Props | Behavior & Notes |
| :--- | :--- | :--- |
| **`TextField`** | `placeholder?: string; disabled?: boolean; type?: string` | Controlled `<Input>`, defaults `value` to `''`, `type` to `'text'` (supports `'date'`, etc.). |
| **`NumberField`** | *(none)* | `<Input type='number'>`; empty input coerces to `0`, otherwise `Number(value)`. |
| **`PasswordField`** | `placeholder?: string` | Wraps `@/components/password-input` (`autoComplete='new-password'`). |
| **`TextareaField`** | `placeholder?: string` | Controlled `<Textarea>`, defaults `value` to `''`. |
| **`SelectField`** | `options: SelectOption[]; numeric?: boolean; placeholder?: string` | Single-select Radix `<Select>`. Set `numeric` when form field is `number` (converts selected string via `Number(v)`). **Never pass `value: ''` in `options`** (use `'__none__'` sentinel if needed). |
| **`StatusField`** | `label?: ReactNode` | Preset `<SelectField numeric>` with `[{ label: '启用', value: '1' }, { label: '停用', value: '2' }]`. |
| **`SwitchField`** | *(none)* | Bordered horizontal card with `label`, optional `description`, and `<Switch>`. |
| **`TreeSelectField`** | `options: TreeOption[]; allowRoot?: string; placeholder?: string` | Wraps `TreeSelect`. Pass `allowRoot='顶级...'` when root `'0'` is selectable. |
| **`MultiSelectField`** | `options: SelectOption[]` | Wraps `MultiSelect` for `string[]` fields (e.g., `roleIds`). |
| **`IconField`** | *(none)* | Wraps `IconPicker` for selecting a registered icon name from `@/lib/icons`. |

### 1.6 `@/components/pro/checkbox-tree`
- **`CheckboxTree`**: `{ nodes: CheckNode[]; value: string[]; onChange: (value: string[]) => void; className?: string }`
  Cascading selection tree with Select All / Clear / Expand All / Collapse All buttons. Checking a node selects all descendants **and** all ancestors; unchecking removes descendants and prunes ancestors with no remaining selected descendants.
- **`type CheckNode`**: `{ id: string; label: string; extra?: string; children?: CheckNode[] }`.

### 1.7 `@/components/pro/tree-select`
- **`TreeSelect`**: `{ options: TreeOption[]; value?: string; onChange: (value: string) => void; placeholder?: string; allowRoot?: string; disabled?: boolean; className?: string }`
  Searchable single-select tree popover. When `allowRoot` text is supplied (e.g. `'主类目'`), clicking that root row emits `'0'`.
- **`type TreeOption`**: `{ id: string; label: string; disabled?: boolean; children?: TreeOption[] }`.

### 1.8 `@/components/pro/multi-select`
- **`MultiSelect`**: `{ options: SelectOption[]; value: string[]; onChange: (v: string[]) => void; placeholder?: string }`
  `cmdk`-powered searchable multi-select popover displaying removable `<Badge>` chips.
- **`type SelectOption`**: `{ label: string; value: string; disabled?: boolean }`.

### 1.9 `@/components/pro/icon-picker`
- **`IconPicker`**: `{ value?: string; onChange: (v: string) => void }` — searchable 6-column icon grid popover backed by `@/lib/icons` (`iconRegistry`), including a `'无'` option emitting `''`.
- **`DynamicIcon`**: `{ name?: string; className?: string }` — renders `iconRegistry[name]` or `null`.

### 1.10 `@/components/pro/tree-utils`
- **`deptToOptions(depts: Dept[], exclude?: string): TreeOption[]`** — converts `Dept[]` tree into `TreeOption[]`, excluding `exclude` and its entire subtree (use when editing a department so it cannot pick itself or a child as parent).
- **`deptToCheckNodes(depts: Dept[]): CheckNode[]`** — converts `Dept[]` tree for custom `DataScope` `CheckboxTree`.
- **`permToCheckNodes(perms: Permission[]): CheckNode[]`** — converts `Permission[]` tree for role/package authorization `CheckboxTree` (displays permission `code` or localized type label in `extra`).

---

## 2. Auth & Layout Wrappers

- **`Can`** (`@/components/auth/can`, named export):
  `{ perm: string | string[]; children: ReactNode; fallback?: ReactNode }`
  Renders `children` if the current user holds `perm` (or **any** code when `perm` is `string[]`; `super_admin` always passes); otherwise renders `fallback` (default `null`).
- **`Main`** (`@/components/layout/main`, named export):
  `React.HTMLAttributes<HTMLElement> & { fixed?: boolean; fluid?: boolean; ref?: React.Ref<HTMLElement> }`
  Standard `<main id='content'>` content container. Typical list page usage: `<Main className='flex flex-1 flex-col gap-4'>`.

---

## 3. Custom Hooks (`web/src/hooks/`)

> **Export Trap**: `useDialogState` is a **`default` export**; all other hooks are **named exports**. Also note `use-mobile.tsx` exports **`useIsMobile`** (not `useMobile`).

| Import Statement | Signature & Purpose |
| :--- | :--- |
| `import { useListQuery } from '@/hooks/use-list-query'` | `useListQuery<F extends object, T>(key: string, fetcher: (q: F & PageParams) => Promise<PageResult<T>>, initialFilters: F, options?: { enabled?: boolean; pageSize?: number })`<br>Manages `[key, filters, page, pageSize]` with `keepPreviousData` (default `pageSize = 20`). Returns `{ data, isLoading, isFetching, refetch, filters, search, pagination }` where `search(nextFilters)` resets `page` to `1`. |
| `import { useDict } from '@/hooks/use-dict'` | `useDict(typeCode: string): DictOption[]`<br>Fetches `dictApi.getDictOptions(typeCode)` with 5-minute `staleTime` (`queryKey: ['dict', typeCode]`), returning `[]` until loaded. |
| `import { usePermission } from '@/hooks/use-permission'` | `usePermission(): (code: string) => boolean`<br>Subscribes to `useAuthStore((s) => s.me)` for reactive re-renders and returns `hasPerm(code)`. |
| `import { useIsMobile } from '@/hooks/use-mobile'` | `useIsMobile(): boolean`<br>SSR-safe `useSyncExternalStore` media query check for `< 768px`. |
| `import useDialogState from '@/hooks/use-dialog-state'` | `useDialogState<T extends string \| boolean>(initialState?: T \| null): readonly [T \| null, (str: T \| null) => void]`<br>**Default export.** Toggles state back to `null` when called with the currently active value. |

---

## 4. `web/src/lib/` & `web/src/api/client.ts` Utilities

- **`@/lib/handle-server-error`**:
  - `handleServerError<T extends FieldValues>(error: unknown, form?: UseFormReturn<T>): void` — maps `ApiError.errors` (`FieldError[]` from `40000` responses) onto `form.setError(fe.field, { type: 'server', message: fe.message })` and triggers `toast.error(error.message)`. Pair with `useMutation({ meta: { silent: true } })`.
- **`@/lib/format`**:
  - `formatDateTime(value?: string | null): string` — formats ISO timestamp to local `'yyyy-MM-dd HH:mm:ss'` (or `'-'` when empty).
  - `formatDate(value?: string | null): string` — formats ISO timestamp to local `'yyyy-MM-dd'` (or `'-'` when empty).
- **`@/lib/icons`**:
  - `iconRegistry: Record<string, LucideIcon>`, `iconNames: string[]`, `getIcon(name?: string): LucideIcon | undefined`. Add new Lucide icons here before referencing them in `sys_permission.icon`.
- **`@/lib/tree`**:
  - `flattenTree<T>(nodes: T[]): T[]`, `parentMap<T>(nodes: T[])`, `descendantIds<T>(node: T): string[]`, `filterTree<T>(nodes: T[], predicate): T[]`, `type TreeNode`.
- **`@/lib/utils`**:
  - `cn(...inputs: ClassValue[]): string`, `getPageNumbers(currentPage, totalPages)`, `getDisplayNameInitials(displayName)`, `sleep(ms?)`.
- **`@/lib/token`**:
  - `tokenStorage` (`getAccess`, `getRefresh`, `set`, `clear`, `getLastTenant`, `setLastTenant` — uses `localStorage` keys `rbac.accessToken`, `rbac.refreshToken`, `rbac.lastTenantCode`).
- **`@/lib/cookies`**:
  - `getCookie(name)`, `setCookie(name, value, maxAge?)`, `removeCookie(name)`.
- **`@/api/client`**:
  - `api` (`get`, `post`, `put`, `delete`), `request<T>(config)`, `ApiError` (`code`, `status`, `errors`, `requestId`), `ErrorCode`, `API_BASE_URL`, `onUnauthorized`.
