import { useMemo, useState } from 'react'
import { Check, ChevronsUpDown, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { flattenTree } from '@/lib/tree'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { ScrollArea } from '@/components/ui/scroll-area'

export interface TreeOption {
  id: string
  label: string
  disabled?: boolean
  children?: TreeOption[]
}

interface TreeSelectProps {
  options: TreeOption[]
  value?: string
  onChange: (value: string) => void
  placeholder?: string
  /** 允许选择“无（根节点）”，值为 '0' */
  allowRoot?: string
  disabled?: boolean
  className?: string
}

/** 树形单选下拉 */
export function TreeSelect({
  options,
  value,
  onChange,
  placeholder,
  allowRoot,
  disabled,
  className,
}: TreeSelectProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')

  const flat = useMemo(() => {
    const out: { node: TreeOption; depth: number }[] = []
    const walk = (list: TreeOption[], depth: number) => {
      for (const n of list) {
        out.push({ node: n, depth })
        if (n.children?.length) walk(n.children, depth + 1)
      }
    }
    walk(options, 0)
    return out
  }, [options])

  const selected =
    value === '0' && allowRoot
      ? allowRoot
      : flattenTree(options).find((n) => n.id === value)?.label

  const kw = keyword.trim().toLowerCase()
  const visible = kw
    ? flat.filter((f) => f.node.label.toLowerCase().includes(kw))
    : flat

  const pick = (id: string) => {
    onChange(id)
    setOpen(false)
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          type='button'
          variant='outline'
          role='combobox'
          disabled={disabled}
          className={cn('w-full justify-between font-normal', className)}
        >
          <span
            className={cn('truncate', !selected && 'text-muted-foreground')}
          >
            {selected ?? placeholder ?? t('common.pleaseSelect')}
          </span>
          <ChevronsUpDown className='opacity-50' />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        className='w-(--radix-popover-trigger-width) p-2'
        align='start'
      >
        <div className='relative mb-2'>
          <Input
            placeholder={t('common.searchPlaceholder')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            className='h-8 pe-7'
          />
          {keyword && (
            <X
              className='absolute end-2 top-2 size-4 cursor-pointer opacity-60'
              onClick={() => setKeyword('')}
            />
          )}
        </div>
        <ScrollArea className='max-h-64'>
          <div className='flex flex-col'>
            {allowRoot && !kw && (
              <OptionRow
                label={allowRoot}
                depth={0}
                active={value === '0'}
                onClick={() => pick('0')}
              />
            )}
            {visible.map(({ node, depth }) => (
              <OptionRow
                key={node.id}
                label={node.label}
                depth={kw ? 0 : depth}
                active={value === node.id}
                disabled={node.disabled}
                onClick={() => pick(node.id)}
              />
            ))}
            {visible.length === 0 && (
              <span className='p-2 text-center text-sm text-muted-foreground'>
                {t('common.noMatch')}
              </span>
            )}
          </div>
        </ScrollArea>
      </PopoverContent>
    </Popover>
  )
}

function OptionRow({
  label,
  depth,
  active,
  disabled,
  onClick,
}: {
  label: string
  depth: number
  active: boolean
  disabled?: boolean
  onClick: () => void
}) {
  return (
    <button
      type='button'
      disabled={disabled}
      onClick={onClick}
      className={cn(
        'flex items-center gap-2 rounded px-2 py-1.5 text-start text-sm hover:bg-accent disabled:pointer-events-none disabled:opacity-40',
        active && 'bg-accent'
      )}
      style={{ paddingInlineStart: 8 + depth * 16 }}
    >
      <Check
        className={cn('size-4 shrink-0', active ? 'opacity-100' : 'opacity-0')}
      />
      <span className='truncate'>{label}</span>
    </button>
  )
}
