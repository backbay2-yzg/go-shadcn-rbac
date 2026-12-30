import { useState } from 'react'
import { Check, ChevronsUpDown, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'

export interface SelectOption {
  label: string
  value: string
  disabled?: boolean
}

/** 多选下拉 */
export function MultiSelect({
  options,
  value,
  onChange,
  placeholder,
}: {
  options: SelectOption[]
  value: string[]
  onChange: (v: string[]) => void
  placeholder?: string
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const toggle = (v: string) =>
    onChange(value.includes(v) ? value.filter((x) => x !== v) : [...value, v])
  const selected = options.filter((o) => value.includes(o.value))

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          type='button'
          variant='outline'
          role='combobox'
          className='h-auto min-h-9 w-full justify-between font-normal'
        >
          <div className='flex flex-wrap gap-1'>
            {selected.length === 0 && (
              <span className='text-muted-foreground'>
                {placeholder ?? t('common.pleaseSelect')}
              </span>
            )}
            {selected.map((o) => (
              <Badge key={o.value} variant='secondary' className='gap-1'>
                {o.label}
                <X
                  className='size-3 cursor-pointer'
                  onClick={(e) => {
                    e.stopPropagation()
                    toggle(o.value)
                  }}
                />
              </Badge>
            ))}
          </div>
          <ChevronsUpDown className='opacity-50' />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        className='w-(--radix-popover-trigger-width) p-0'
        align='start'
      >
        <Command>
          <CommandInput placeholder={t('common.searchPlaceholder')} />
          <CommandList>
            <CommandEmpty>{t('common.noMatch')}</CommandEmpty>
            <CommandGroup>
              {options.map((o) => (
                <CommandItem
                  key={o.value}
                  value={o.value}
                  keywords={[o.label]}
                  disabled={o.disabled}
                  onSelect={() => toggle(o.value)}
                >
                  <Check
                    className={cn(
                      'size-4',
                      value.includes(o.value) ? 'opacity-100' : 'opacity-0'
                    )}
                  />
                  {o.label}
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
