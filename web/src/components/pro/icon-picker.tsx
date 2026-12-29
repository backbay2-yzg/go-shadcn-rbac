import { createElement, useState } from 'react'
import { iconNames, iconRegistry } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'

/** 按名称渲染图标 */
export function DynamicIcon({ name, className }: { name?: string; className?: string }) {
  const Icon = name ? iconRegistry[name] : undefined
  return Icon ? createElement(Icon, { className }) : null
}

/** 图标选择器（来源：lib/icons.ts 注册表） */
export function IconPicker({
  value,
  onChange,
}: {
  value?: string
  onChange: (v: string) => void
}) {
  const [open, setOpen] = useState(false)
  const [kw, setKw] = useState('')
  const list = iconNames.filter((n) => n.toLowerCase().includes(kw.toLowerCase()))
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button type='button' variant='outline' className='w-full justify-start font-normal'>
          <DynamicIcon name={value} className='size-4' />
          <span className={cn(!value && 'text-muted-foreground')}>{value || '选择图标'}</span>
        </Button>
      </PopoverTrigger>
      <PopoverContent className='w-80 p-2' align='start'>
        <Input placeholder='搜索图标' value={kw} onChange={(e) => setKw(e.target.value)} className='mb-2 h-8' />
        <div className='grid max-h-60 grid-cols-6 gap-1 overflow-auto'>
          <button
            type='button'
            title='无'
            className='flex h-9 items-center justify-center rounded border text-xs text-muted-foreground hover:bg-accent'
            onClick={() => {
              onChange('')
              setOpen(false)
            }}
          >
            无
          </button>
          {list.map((name) => {
            const Icon = iconRegistry[name]!
            return (
              <button
                key={name}
                type='button'
                title={name}
                className={cn(
                  'flex h-9 items-center justify-center rounded border hover:bg-accent',
                  value === name && 'border-primary bg-accent'
                )}
                onClick={() => {
                  onChange(name)
                  setOpen(false)
                }}
              >
                <Icon className='size-4' />
              </button>
            )
          })}
        </div>
      </PopoverContent>
    </Popover>
  )
}
