import { useMemo, useState } from 'react'
import { ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { flattenTree, parentMap } from '@/lib/tree'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'

export interface CheckNode {
  id: string
  label: string
  /** 标签后的辅助说明，如权限码 */
  extra?: string
  children?: CheckNode[]
}

interface CheckboxTreeProps {
  nodes: CheckNode[]
  value: string[]
  onChange: (value: string[]) => void
  className?: string
}

/**
 * 级联勾选树（用于分配权限 / 自定义数据范围）。
 * - 勾选：节点 + 全部子孙 + 全部祖先
 * - 取消：节点 + 全部子孙；没有任何已选子孙的祖先也会被移除
 * 输出值包含祖先节点（菜单可见性依赖上级目录）。
 */
export function CheckboxTree({
  nodes,
  value,
  onChange,
  className,
}: CheckboxTreeProps) {
  const { t } = useTranslation()
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({})
  const selected = useMemo(() => new Set(value), [value])
  const parents = useMemo(() => parentMap(nodes), [nodes])
  const allIds = useMemo(() => flattenTree(nodes).map((n) => n.id), [nodes])

  const descOf = (n: CheckNode) =>
    flattenTree(n.children ?? []).map((c) => c.id)

  const stateOf = (n: CheckNode): boolean | 'indeterminate' => {
    const desc = descOf(n)
    if (desc.length === 0) return selected.has(n.id)
    const count = desc.filter((id) => selected.has(id)).length
    if (count === desc.length) return true
    if (count > 0) return 'indeterminate'
    return selected.has(n.id)
  }

  const toggle = (n: CheckNode) => {
    const next = new Set(selected)
    const desc = descOf(n)
    if (stateOf(n) !== true) {
      next.add(n.id)
      desc.forEach((id) => next.add(id))
      for (let p = parents[n.id]; p; p = parents[p]) next.add(p)
    } else {
      next.delete(n.id)
      desc.forEach((id) => next.delete(id))
      // 清理不再有已选子孙的祖先
      const byId = new Map(flattenTree(nodes).map((x) => [x.id, x]))
      for (let p = parents[n.id]; p; p = parents[p]) {
        const pn = byId.get(p)
        if (pn && !descOf(pn).some((id) => next.has(id))) next.delete(p)
      }
    }
    onChange([...next])
  }

  const render = (list: CheckNode[], depth: number) =>
    list.map((n) => {
      const hasChildren = !!n.children?.length
      const isCollapsed = collapsed[n.id]
      return (
        <div key={n.id}>
          <div
            className='flex items-center gap-2 rounded px-1 py-1 hover:bg-muted/60'
            style={{ paddingInlineStart: depth * 20 }}
          >
            {hasChildren ? (
              <button
                type='button'
                className='rounded p-0.5 hover:bg-muted'
                onClick={() =>
                  setCollapsed((s) => ({ ...s, [n.id]: !s[n.id] }))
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
            <Checkbox
              checked={stateOf(n)}
              onCheckedChange={() => toggle(n)}
              id={`ct-${n.id}`}
            />
            <label htmlFor={`ct-${n.id}`} className='cursor-pointer text-sm'>
              {n.label}
            </label>
            {n.extra && (
              <span className='text-xs text-muted-foreground'>{n.extra}</span>
            )}
          </div>
          {hasChildren && !isCollapsed && render(n.children!, depth + 1)}
        </div>
      )
    })

  return (
    <div className={cn('flex flex-col gap-2', className)}>
      <div className='flex gap-2'>
        <Button
          type='button'
          size='sm'
          variant='outline'
          onClick={() => onChange(allIds)}
        >
          {t('common.selectAll')}
        </Button>
        <Button
          type='button'
          size='sm'
          variant='outline'
          onClick={() => onChange([])}
        >
          {t('common.clear')}
        </Button>
        <Button
          type='button'
          size='sm'
          variant='outline'
          onClick={() => setCollapsed({})}
        >
          {t('common.expandAll')}
        </Button>
        <Button
          type='button'
          size='sm'
          variant='outline'
          onClick={() =>
            setCollapsed(
              Object.fromEntries(flattenTree(nodes).map((n) => [n.id, true]))
            )
          }
        >
          {t('common.collapseAll')}
        </Button>
      </div>
      <div className='max-h-[50vh] overflow-auto rounded-md border p-2'>
        {nodes.length === 0 ? (
          <p className='p-4 text-center text-sm text-muted-foreground'>
            {t('common.noData')}
          </p>
        ) : (
          render(nodes, 0)
        )}
      </div>
    </div>
  )
}
