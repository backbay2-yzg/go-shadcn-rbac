import { useState, type ReactNode } from 'react'
import { ChevronRight, Loader2, Rows3, SlidersHorizontal } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatNumber } from '@/lib/format'
import { cn, getPageNumbers } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

export interface Column<T> {
  key: string
  title: ReactNode
  /** 自定义单元格；不传时显示 row[key] */
  render?: (row: T, index: number) => ReactNode
  className?: string
  /** 固定宽度，如 'w-40' */
  width?: string
}

export interface PaginationProps {
  page: number
  pageSize: number
  total: number
  onChange: (page: number, pageSize: number) => void
}

interface DataTableProps<T> {
  columns: Column<T>[]
  data: T[] | undefined
  rowKey: (row: T) => string
  loading?: boolean
  pagination?: PaginationProps
  emptyText?: string
  /** 树形表格：返回子节点即开启（第一列显示展开图标） */
  getChildren?: (row: T) => T[] | undefined
  /** 树形默认展开层级，默认全部展开 */
  defaultExpandDepth?: number
  /** 可选多选：传入受控选中行键列表与变更回调即开启复选框列 */
  selectedKeys?: string[]
  onSelectedKeysChange?: (keys: string[]) => void
  /** 隐藏列显隐与密度工具栏（默认展示） */
  hideToolbar?: boolean
  className?: string
}

/**
 * 通用数据表格：服务端分页 + 可选树形展开 + 可选多选 + 列显隐/密度切换。
 */
export function DataTable<T>({
  columns,
  data,
  rowKey,
  loading,
  pagination,
  emptyText,
  getChildren,
  defaultExpandDepth = Infinity,
  selectedKeys,
  onSelectedKeysChange,
  hideToolbar = false,
  className,
}: DataTableProps<T>) {
  const { t } = useTranslation()
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({})
  const [hiddenCols, setHiddenCols] = useState<Record<string, boolean>>({})
  const [density, setDensity] = useState<'normal' | 'compact'>('normal')

  const toggleableCols = columns.filter((c) => c.key !== 'actions')
  const visibleColumns = columns.filter(
    (c) => c.key === 'actions' || !hiddenCols[c.key]
  )
  const cellPad = density === 'compact' ? 'py-1.5' : ''

  const rows: { row: T; depth: number; hasChildren: boolean }[] = []
  const walk = (list: T[], depth: number) => {
    for (const row of list) {
      const children = getChildren?.(row) ?? []
      rows.push({ row, depth, hasChildren: children.length > 0 })
      const key = rowKey(row)
      const isCollapsed = collapsed[key] ?? depth >= defaultExpandDepth
      if (children.length > 0 && !isCollapsed) walk(children, depth + 1)
    }
  }
  walk(data ?? [], 0)

  const toggle = (key: string, depth: number) =>
    setCollapsed((s) => ({
      ...s,
      [key]: !(s[key] ?? depth >= defaultExpandDepth),
    }))

  const selectable = !!onSelectedKeysChange
  const selectedSet = new Set(selectedKeys ?? [])
  const visibleKeys = rows.map((r) => rowKey(r.row))
  const allChecked =
    selectable &&
    visibleKeys.length > 0 &&
    visibleKeys.every((k) => selectedSet.has(k))
  const someChecked =
    selectable && !allChecked && visibleKeys.some((k) => selectedSet.has(k))

  const toggleAll = (checked: boolean) => {
    if (!onSelectedKeysChange) return
    if (checked) {
      onSelectedKeysChange(
        Array.from(new Set([...(selectedKeys ?? []), ...visibleKeys]))
      )
    } else {
      const visibleSet = new Set(visibleKeys)
      onSelectedKeysChange(
        (selectedKeys ?? []).filter((k) => !visibleSet.has(k))
      )
    }
  }

  const toggleOne = (key: string, checked: boolean) => {
    if (!onSelectedKeysChange) return
    if (checked) {
      onSelectedKeysChange(Array.from(new Set([...(selectedKeys ?? []), key])))
    } else {
      onSelectedKeysChange((selectedKeys ?? []).filter((k) => k !== key))
    }
  }

  return (
    <div className={cn('flex flex-col gap-2', className)}>
      {!hideToolbar && toggleableCols.length > 1 && (
        <div className='flex items-center justify-end gap-1.5'>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            className='h-7 gap-1 px-2 text-xs text-muted-foreground'
            onClick={() =>
              setDensity((d) => (d === 'normal' ? 'compact' : 'normal'))
            }
            title={t('common.density')}
          >
            <Rows3 className='size-3.5' />
            {density === 'compact'
              ? t('common.densityCompact')
              : t('common.densityNormal')}
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                type='button'
                variant='ghost'
                size='sm'
                className='h-7 gap-1 px-2 text-xs text-muted-foreground'
              >
                <SlidersHorizontal className='size-3.5' />
                {t('common.columns')}
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align='end' className='w-44'>
              <DropdownMenuLabel className='text-xs'>
                {t('common.columns')}
              </DropdownMenuLabel>
              <DropdownMenuSeparator />
              {toggleableCols.map((c) => {
                const visible = !hiddenCols[c.key]
                return (
                  <DropdownMenuCheckboxItem
                    key={c.key}
                    checked={visible}
                    onCheckedChange={(checked) => {
                      // 至少保留一列可见
                      const visibleCount = toggleableCols.filter(
                        (x) => !hiddenCols[x.key]
                      ).length
                      if (!checked && visibleCount <= 1) return
                      setHiddenCols((prev) => ({ ...prev, [c.key]: !checked }))
                    }}
                  >
                    {c.title}
                  </DropdownMenuCheckboxItem>
                )
              })}
              {Object.values(hiddenCols).some(Boolean) && (
                <>
                  <DropdownMenuSeparator />
                  <button
                    type='button'
                    className='w-full rounded-sm px-2 py-1 text-start text-xs text-primary hover:bg-accent'
                    onClick={() => setHiddenCols({})}
                  >
                    {t('common.resetColumns')}
                  </button>
                </>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      )}

      <div className='relative overflow-hidden rounded-md border'>
        <Table>
          <TableHeader>
            <TableRow>
              {selectable && (
                <TableHead className={cn('w-10', cellPad)}>
                  <Checkbox
                    checked={
                      allChecked ? true : someChecked ? 'indeterminate' : false
                    }
                    onCheckedChange={(v) => toggleAll(v === true)}
                    aria-label={t('common.selectAll')}
                  />
                </TableHead>
              )}
              {visibleColumns.map((c) => (
                <TableHead
                  key={c.key}
                  className={cn(c.width, c.className, cellPad)}
                >
                  {c.title}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.length === 0 ? (
              <TableRow>
                <TableCell
                  colSpan={visibleColumns.length + (selectable ? 1 : 0)}
                  className='h-24 text-center text-muted-foreground'
                >
                  {loading
                    ? t('common.loading')
                    : (emptyText ?? t('common.noData'))}
                </TableCell>
              </TableRow>
            ) : (
              rows.map(({ row, depth, hasChildren }, i) => {
                const key = rowKey(row)
                const isCollapsed =
                  collapsed[key] ?? depth >= defaultExpandDepth
                return (
                  <TableRow key={key}>
                    {selectable && (
                      <TableCell className={cn('w-10', cellPad)}>
                        <Checkbox
                          checked={selectedSet.has(key)}
                          onCheckedChange={(v) => toggleOne(key, v === true)}
                          aria-label={key}
                        />
                      </TableCell>
                    )}
                    {visibleColumns.map((c, ci) => (
                      <TableCell
                        key={c.key}
                        className={cn(c.width, c.className, cellPad)}
                      >
                        {ci === 0 && getChildren ? (
                          <div
                            className='flex items-center gap-1'
                            style={{ paddingInlineStart: depth * 20 }}
                          >
                            {hasChildren ? (
                              <button
                                type='button'
                                className='rounded p-0.5 hover:bg-muted'
                                onClick={() => toggle(key, depth)}
                                aria-label={
                                  isCollapsed
                                    ? t('common.expand')
                                    : t('common.collapse')
                                }
                              >
                                <ChevronRight
                                  className={cn(
                                    'size-4 transition-transform',
                                    !isCollapsed && 'rotate-90'
                                  )}
                                />
                              </button>
                            ) : (
                              <span className='inline-block w-5' />
                            )}
                            {renderCell(c, row, i)}
                          </div>
                        ) : (
                          renderCell(c, row, i)
                        )}
                      </TableCell>
                    ))}
                  </TableRow>
                )
              })
            )}
          </TableBody>
        </Table>
        {loading && rows.length > 0 && (
          <div className='absolute inset-0 flex items-center justify-center bg-background/40'>
            <Loader2 className='size-5 animate-spin text-muted-foreground' />
          </div>
        )}
      </div>
      {pagination && <TablePagination {...pagination} />}
    </div>
  )
}

function renderCell<T>(c: Column<T>, row: T, index: number): ReactNode {
  if (c.render) return c.render(row, index)
  const v = (row as Record<string, unknown>)[c.key]
  return v === undefined || v === null || v === '' ? '-' : String(v)
}

export function TablePagination({
  page,
  pageSize,
  total,
  onChange,
}: PaginationProps) {
  const { t } = useTranslation()
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  const pages = getPageNumbers(page, totalPages)
  return (
    <div className='flex flex-wrap items-center justify-between gap-2 px-1 text-sm'>
      <span className='text-muted-foreground'>
        {t('common.totalItems', { total: formatNumber(total) })}
      </span>
      <div className='flex items-center gap-2'>
        <Select
          value={String(pageSize)}
          onValueChange={(v) => onChange(1, Number(v))}
        >
          <SelectTrigger className='h-8 w-28'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent side='top'>
            {[10, 20, 50, 100].map((s) => (
              <SelectItem key={s} value={String(s)}>
                {t('common.perPage', { size: s })}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button
          variant='outline'
          size='sm'
          disabled={page <= 1}
          onClick={() => onChange(page - 1, pageSize)}
        >
          {t('common.prevPage')}
        </Button>
        {pages.map((p, i) =>
          p === '...' ? (
            <span key={`e${i}`} className='px-1 text-muted-foreground'>
              …
            </span>
          ) : (
            <Button
              key={p}
              variant={p === page ? 'default' : 'outline'}
              size='sm'
              className='min-w-8'
              onClick={() => onChange(Number(p), pageSize)}
            >
              {p}
            </Button>
          )
        )}
        <Button
          variant='outline'
          size='sm'
          disabled={page >= totalPages}
          onClick={() => onChange(page + 1, pageSize)}
        >
          {t('common.nextPage')}
        </Button>
      </div>
    </div>
  )
}
