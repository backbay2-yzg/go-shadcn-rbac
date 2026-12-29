import { useState, type ReactNode } from 'react'
import { ChevronRight, Loader2 } from 'lucide-react'
import { cn, getPageNumbers } from '@/lib/utils'
import { Button } from '@/components/ui/button'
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
  className?: string
}

/**
 * 通用数据表格：服务端分页 + 可选树形展开。
 * 刻意不依赖 TanStack Table，保持实现简单、便于 AI 与开发者扩展。
 */
export function DataTable<T>({
  columns,
  data,
  rowKey,
  loading,
  pagination,
  emptyText = '暂无数据',
  getChildren,
  defaultExpandDepth = Infinity,
  className,
}: DataTableProps<T>) {
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({})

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

  return (
    <div className={cn('flex flex-col gap-3', className)}>
      <div className='relative overflow-hidden rounded-md border'>
        <Table>
          <TableHeader>
            <TableRow>
              {columns.map((c) => (
                <TableHead key={c.key} className={cn(c.width, c.className)}>
                  {c.title}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.length === 0 ? (
              <TableRow>
                <TableCell
                  colSpan={columns.length}
                  className='h-24 text-center text-muted-foreground'
                >
                  {loading ? '加载中…' : emptyText}
                </TableCell>
              </TableRow>
            ) : (
              rows.map(({ row, depth, hasChildren }, i) => {
                const key = rowKey(row)
                const isCollapsed = collapsed[key] ?? depth >= defaultExpandDepth
                return (
                  <TableRow key={key}>
                    {columns.map((c, ci) => (
                      <TableCell key={c.key} className={cn(c.width, c.className)}>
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
                                aria-label={isCollapsed ? '展开' : '收起'}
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
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  const pages = getPageNumbers(page, totalPages)
  return (
    <div className='flex flex-wrap items-center justify-between gap-2 px-1 text-sm'>
      <span className='text-muted-foreground'>共 {total} 条</span>
      <div className='flex items-center gap-2'>
        <Select
          value={String(pageSize)}
          onValueChange={(v) => onChange(1, Number(v))}
        >
          <SelectTrigger className='h-8 w-24'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent side='top'>
            {[10, 20, 50, 100].map((s) => (
              <SelectItem key={s} value={String(s)}>
                {s} 条/页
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
          上一页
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
          下一页
        </Button>
      </div>
    </div>
  )
}
