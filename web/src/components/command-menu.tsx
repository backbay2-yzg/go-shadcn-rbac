import React from 'react'
import { useNavigate } from '@tanstack/react-router'
import { ArrowRight, ChevronRight, Laptop, Moon, Sun } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { useSearch } from '@/context/search-provider'
import { useTheme } from '@/context/theme-provider'
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from '@/components/ui/command'
import {
  extractEmbedUrl,
  isSafeHttpUrl,
  menusToNavGroups,
} from './layout/menu-utils'
import { ScrollArea } from './ui/scroll-area'

/** 全局搜索（Ctrl/⌘ + K）：按当前用户可见菜单搜索 */
export function CommandMenu() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { setTheme } = useTheme()
  const { open, setOpen } = useSearch()
  const menus = useAuthStore((s) => s.menus)
  const groups = menusToNavGroups(menus)

  const runCommand = React.useCallback(
    (command: () => unknown) => {
      setOpen(false)
      command()
    },
    [setOpen]
  )

  const goto = (url: string, external?: boolean) =>
    runCommand(() => {
      const embedTarget = extractEmbedUrl(url)
      if (embedTarget !== null) {
        void navigate({ to: '/embed', search: { url: embedTarget } })
        return
      }
      if (external) {
        if (isSafeHttpUrl(url)) {
          window.open(url, '_blank', 'noopener,noreferrer')
        }
        return
      }
      void navigate({ to: url })
    })

  return (
    <CommandDialog modal open={open} onOpenChange={setOpen}>
      <CommandInput placeholder={t('nav.commandPlaceholder')} />
      <CommandList>
        <ScrollArea type='hover' className='h-72 pe-1'>
          <CommandEmpty>{t('nav.commandEmpty')}</CommandEmpty>
          {groups.map((group) => (
            <CommandGroup key={group.title} heading={group.title}>
              {group.items.map((navItem, i) => {
                if (navItem.url)
                  return (
                    <CommandItem
                      key={`${navItem.url}-${i}`}
                      value={navItem.title}
                      onSelect={() => goto(navItem.url!, navItem.external)}
                    >
                      <div className='flex size-4 items-center justify-center'>
                        <ArrowRight className='size-2 text-muted-foreground/80' />
                      </div>
                      {navItem.title}
                    </CommandItem>
                  )
                return navItem.items?.map((sub, j) => (
                  <CommandItem
                    key={`${sub.url}-${j}`}
                    value={`${navItem.title} ${sub.title}`}
                    onSelect={() => goto(sub.url, sub.external)}
                  >
                    <div className='flex size-4 items-center justify-center'>
                      <ArrowRight className='size-2 text-muted-foreground/80' />
                    </div>
                    {navItem.title} <ChevronRight /> {sub.title}
                  </CommandItem>
                ))
              })}
            </CommandGroup>
          ))}
          <CommandSeparator />
          <CommandGroup heading={t('nav.theme')}>
            <CommandItem onSelect={() => runCommand(() => setTheme('light'))}>
              <Sun /> <span>{t('nav.themeLight')}</span>
            </CommandItem>
            <CommandItem onSelect={() => runCommand(() => setTheme('dark'))}>
              <Moon className='scale-90' />
              <span>{t('nav.themeDark')}</span>
            </CommandItem>
            <CommandItem onSelect={() => runCommand(() => setTheme('system'))}>
              <Laptop />
              <span>{t('nav.themeSystem')}</span>
            </CommandItem>
          </CommandGroup>
        </ScrollArea>
      </CommandList>
    </CommandDialog>
  )
}
