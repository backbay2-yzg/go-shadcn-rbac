import { useEffect } from 'react'
import { useLocation, useNavigate } from '@tanstack/react-router'
import { ChevronDown, RotateCw, X } from 'lucide-react'
import { useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '@/stores/auth-store'
import { HOME_TAB, useTabsStore } from '@/stores/tabs-store'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

/** 静态页面标题（不在菜单中的页面） */
const STATIC_TITLES: Record<string, string> = {
  '/': HOME_TAB.title,
  '/profile': '个人中心',
}

/**
 * 多标签页：路由变化时自动打开标签；支持关闭、关闭其他/左侧/右侧/全部、刷新。
 * 刷新会使当前页面重新挂载并重新请求数据。
 */
export function TabsBar() {
  const pathname = useLocation({ select: (l) => l.pathname })
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const menuByPath = useAuthStore((s) => s.menuByPath)
  const { tabs, open, close, closeOthers, closeLeft, closeRight, closeAll, refresh } = useTabsStore()

  useEffect(() => {
    const title = menuByPath[pathname]?.title ?? STATIC_TITLES[pathname]
    if (title) open({ path: pathname, title, fixed: pathname === '/' })
  }, [pathname, menuByPath, open])

  const go = (path: string | null) => {
    if (path) navigate({ to: path })
  }

  const doRefresh = () => {
    refresh(pathname)
    void queryClient.invalidateQueries()
  }

  return (
    <div className='flex h-10 items-center gap-1 border-b bg-background px-2'>
      <div className='flex flex-1 items-center gap-1 overflow-x-auto [scrollbar-width:none]'>
        {tabs.map((t) => {
          const active = t.path === pathname
          return (
            <div
              key={t.path}
              role='tab'
              aria-selected={active}
              onClick={() => navigate({ to: t.path })}
              onAuxClick={(e) => {
                if (e.button === 1 && !t.fixed) go(close(t.path, pathname))
              }}
              className={cn(
                'group flex h-7 shrink-0 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-xs transition-colors select-none',
                active
                  ? 'border-primary/40 bg-primary/10 text-primary'
                  : 'border-transparent text-muted-foreground hover:bg-muted'
              )}
            >
              <span className='max-w-32 truncate'>{t.title}</span>
              {!t.fixed && (
                <X
                  className='size-3.5 rounded opacity-60 hover:bg-muted-foreground/20 hover:opacity-100'
                  onClick={(e) => {
                    e.stopPropagation()
                    go(close(t.path, pathname))
                  }}
                />
              )}
            </div>
          )
        })}
      </div>
      <Button variant='ghost' size='icon' className='size-7' title='刷新当前页' onClick={doRefresh}>
        <RotateCw className='size-3.5' />
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant='ghost' size='icon' className='size-7' title='标签操作'>
            <ChevronDown className='size-4' />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align='end'>
          <DropdownMenuItem onClick={doRefresh}>刷新当前</DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem onClick={() => go(close(pathname, pathname))}>关闭当前</DropdownMenuItem>
          <DropdownMenuItem onClick={() => closeOthers(pathname)}>关闭其他</DropdownMenuItem>
          <DropdownMenuItem onClick={() => closeLeft(pathname)}>关闭左侧</DropdownMenuItem>
          <DropdownMenuItem onClick={() => closeRight(pathname)}>关闭右侧</DropdownMenuItem>
          <DropdownMenuItem
            onClick={() => {
              closeAll()
              navigate({ to: HOME_TAB.path })
            }}
          >
            关闭全部
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  )
}
