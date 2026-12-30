import { useEffect, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useLocation, useNavigate } from '@tanstack/react-router'
import { translateMenu } from '@/i18n'
import { ChevronDown, Pin, PinOff, RotateCw, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { HOME_TAB, useTabsStore, type Tab } from '@/stores/tabs-store'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { findEmbedMenuByUrl } from './menu-utils'

interface ContextMenuState {
  tab: Tab
  x: number
  y: number
}

const EMBED_TAB_PREFIX = '/embed?url='

function parseEmbedTabUrl(tabPath: string): string | null {
  if (!tabPath.startsWith(EMBED_TAB_PREFIX)) return null
  try {
    return decodeURIComponent(tabPath.slice(EMBED_TAB_PREFIX.length))
  } catch {
    return null
  }
}

/**
 * 多标签页：路由变化时自动打开标签；支持右键菜单、固定/取消固定、关闭其他/左侧/右侧/全部、刷新。
 */
export function TabsBar() {
  const { t } = useTranslation()
  const loc = useLocation({
    select: (l) => ({
      pathname: l.pathname,
      embedUrl:
        typeof (l.search as Record<string, unknown>)?.url === 'string'
          ? ((l.search as Record<string, unknown>).url as string)
          : '',
    }),
  })
  const activeTabPath =
    loc.pathname === '/embed' && loc.embedUrl
      ? `${EMBED_TAB_PREFIX}${encodeURIComponent(loc.embedUrl)}`
      : loc.pathname
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const menuByPath = useAuthStore((s) => s.menuByPath)
  const menus = useAuthStore((s) => s.menus)
  const {
    tabs,
    open,
    close,
    closeOthers,
    closeLeft,
    closeRight,
    closeAll,
    togglePin,
    refresh,
  } = useTabsStore()
  const [ctxMenu, setCtxMenu] = useState<ContextMenuState | null>(null)

  const resolveTabTitle = (path: string, fallback?: string) => {
    const embedUrl = parseEmbedTabUrl(path)
    if (embedUrl) {
      const em = findEmbedMenuByUrl(menus, embedUrl)
      if (em) return translateMenu(em.title, em.i18nKey)
    }
    const m = menuByPath[path]
    if (m) return translateMenu(m.title, m.i18nKey)
    if (path === '/') return t('nav.home')
    if (path === '/profile') return t('nav.profile')
    return fallback ?? ''
  }

  useEffect(() => {
    if (loc.pathname === '/embed' && loc.embedUrl) {
      const em = findEmbedMenuByUrl(menus, loc.embedUrl)
      if (em) open({ path: activeTabPath, title: em.title, fixed: false })
      return
    }
    const m = menuByPath[loc.pathname]
    const title = m
      ? m.title
      : loc.pathname === '/'
        ? HOME_TAB.title
        : loc.pathname === '/profile'
          ? '个人中心'
          : ''
    if (title) open({ path: loc.pathname, title, fixed: loc.pathname === '/' })
  }, [loc.pathname, loc.embedUrl, activeTabPath, menuByPath, menus, open])

  useEffect(() => {
    if (!ctxMenu) return
    const closeMenu = () => setCtxMenu(null)
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setCtxMenu(null)
    }
    window.addEventListener('click', closeMenu)
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('click', closeMenu)
      window.removeEventListener('keydown', onKey)
    }
  }, [ctxMenu])

  const go = (path: string | null) => {
    if (!path) return
    const embedUrl = parseEmbedTabUrl(path)
    if (embedUrl) {
      void navigate({ to: '/embed', search: { url: embedUrl } })
      return
    }
    void navigate({ to: path })
  }

  const doRefresh = (targetPath = activeTabPath) => {
    const key = parseEmbedTabUrl(targetPath) ? '/embed' : targetPath
    refresh(key)
    void queryClient.invalidateQueries()
  }

  const handleCloseLeft = (targetPath: string) => {
    closeLeft(targetPath)
    if (!useTabsStore.getState().tabs.some((x) => x.path === activeTabPath)) {
      go(targetPath)
    }
  }

  const handleCloseRight = (targetPath: string) => {
    closeRight(targetPath)
    if (!useTabsStore.getState().tabs.some((x) => x.path === activeTabPath)) {
      go(targetPath)
    }
  }

  return (
    <div className='relative flex h-10 items-center gap-1 border-b bg-background px-2'>
      <div className='flex flex-1 [scrollbar-width:none] items-center gap-1 overflow-x-auto'>
        {tabs.map((tab) => {
          const active = tab.path === activeTabPath
          const label = resolveTabTitle(tab.path, tab.title)
          const isHome = tab.path === HOME_TAB.path
          return (
            <div
              key={tab.path}
              role='tab'
              aria-selected={active}
              onClick={() => go(tab.path)}
              onContextMenu={(e) => {
                e.preventDefault()
                const x = Math.max(
                  8,
                  Math.min(e.clientX, window.innerWidth - 160)
                )
                const y = Math.max(
                  8,
                  Math.min(e.clientY, window.innerHeight - 240)
                )
                setCtxMenu({ tab, x, y })
              }}
              onAuxClick={(e) => {
                if (e.button === 1 && !tab.fixed)
                  go(close(tab.path, activeTabPath))
              }}
              className={cn(
                'group flex h-7 shrink-0 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-xs transition-colors select-none',
                active
                  ? 'border-primary/40 bg-primary/10 text-primary'
                  : 'border-transparent text-muted-foreground hover:bg-muted'
              )}
            >
              {tab.fixed && !isHome && <Pin className='size-3 opacity-70' />}
              <span className='max-w-32 truncate'>{label}</span>
              {!tab.fixed && (
                <X
                  className='size-3.5 rounded opacity-60 hover:bg-muted-foreground/20 hover:opacity-100'
                  onClick={(e) => {
                    e.stopPropagation()
                    go(close(tab.path, activeTabPath))
                  }}
                />
              )}
            </div>
          )
        })}
      </div>
      <Button
        variant='ghost'
        size='icon'
        className='size-7'
        title={t('nav.refreshPage')}
        onClick={() => doRefresh()}
      >
        <RotateCw className='size-3.5' />
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant='ghost'
            size='icon'
            className='size-7'
            title={t('nav.tabActions')}
          >
            <ChevronDown className='size-4' />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align='end'>
          <DropdownMenuItem onClick={() => doRefresh()}>
            {t('nav.refreshCurrent')}
          </DropdownMenuItem>
          {activeTabPath !== HOME_TAB.path && (
            <DropdownMenuItem onClick={() => togglePin(activeTabPath)}>
              {tabs.find((x) => x.path === activeTabPath)?.fixed
                ? t('nav.unpinTab')
                : t('nav.pinTab')}
            </DropdownMenuItem>
          )}
          <DropdownMenuSeparator />
          <DropdownMenuItem
            onClick={() => go(close(activeTabPath, activeTabPath))}
          >
            {t('nav.closeCurrent')}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => closeOthers(activeTabPath)}>
            {t('nav.closeOthers')}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => handleCloseLeft(activeTabPath)}>
            {t('nav.closeLeft')}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => handleCloseRight(activeTabPath)}>
            {t('nav.closeRight')}
          </DropdownMenuItem>
          <DropdownMenuItem
            onClick={() => {
              closeAll()
              go(HOME_TAB.path)
            }}
          >
            {t('nav.closeAll')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      {ctxMenu && (
        <div
          role='menu'
          style={{ left: ctxMenu.x, top: ctxMenu.y }}
          className='fixed z-50 min-w-36 rounded-md border bg-popover p-1 text-popover-foreground shadow-md'
          onClick={(e) => e.stopPropagation()}
        >
          <button
            type='button'
            className='flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-xs hover:bg-accent'
            onClick={() => {
              doRefresh(ctxMenu.tab.path)
              setCtxMenu(null)
            }}
          >
            <RotateCw className='size-3.5' />
            {t('nav.refreshCurrent')}
          </button>
          {ctxMenu.tab.path !== HOME_TAB.path && (
            <button
              type='button'
              className='flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-xs hover:bg-accent'
              onClick={() => {
                togglePin(ctxMenu.tab.path)
                setCtxMenu(null)
              }}
            >
              {ctxMenu.tab.fixed ? (
                <PinOff className='size-3.5' />
              ) : (
                <Pin className='size-3.5' />
              )}
              {ctxMenu.tab.fixed ? t('nav.unpinTab') : t('nav.pinTab')}
            </button>
          )}
          <div className='my-1 h-px bg-border' />
          <button
            type='button'
            disabled={!!ctxMenu.tab.fixed}
            className='flex w-full items-center rounded-sm px-2 py-1.5 text-xs hover:bg-accent disabled:opacity-40'
            onClick={() => {
              go(close(ctxMenu.tab.path, activeTabPath))
              setCtxMenu(null)
            }}
          >
            {t('nav.closeCurrent')}
          </button>
          <button
            type='button'
            className='flex w-full items-center rounded-sm px-2 py-1.5 text-xs hover:bg-accent'
            onClick={() => {
              closeOthers(ctxMenu.tab.path)
              if (activeTabPath !== ctxMenu.tab.path) go(ctxMenu.tab.path)
              setCtxMenu(null)
            }}
          >
            {t('nav.closeOthers')}
          </button>
          <button
            type='button'
            className='flex w-full items-center rounded-sm px-2 py-1.5 text-xs hover:bg-accent'
            onClick={() => {
              handleCloseLeft(ctxMenu.tab.path)
              setCtxMenu(null)
            }}
          >
            {t('nav.closeLeft')}
          </button>
          <button
            type='button'
            className='flex w-full items-center rounded-sm px-2 py-1.5 text-xs hover:bg-accent'
            onClick={() => {
              handleCloseRight(ctxMenu.tab.path)
              setCtxMenu(null)
            }}
          >
            {t('nav.closeRight')}
          </button>
          <button
            type='button'
            className='flex w-full items-center rounded-sm px-2 py-1.5 text-xs hover:bg-accent'
            onClick={() => {
              closeAll()
              go(HOME_TAB.path)
              setCtxMenu(null)
            }}
          >
            {t('nav.closeAll')}
          </button>
        </div>
      )}
    </div>
  )
}
