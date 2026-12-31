import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Outlet, useLocation, useNavigate } from '@tanstack/react-router'
import { authApi } from '@/api'
import { translateMenu } from '@/i18n'
import { Lock, Maximize2, Minimize2, ShieldAlert, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { useTabsStore } from '@/stores/tabs-store'
import { UI_PREFS_STORAGE_KEY, useUIPrefsStore } from '@/stores/ui-prefs-store'
import { getCookie } from '@/lib/cookies'
import {
  browserNav,
  clearSessionState,
  exitImpersonation,
  hasImpersonateReturnTokens,
  resetInMemorySessionState,
} from '@/lib/session'
import {
  ACCESS_TOKEN_KEY,
  matchesSessionIdentity,
  SESSION_IDENTITY_KEY,
  tokenStorage,
} from '@/lib/token'
import { cn } from '@/lib/utils'
import { LayoutProvider } from '@/context/layout-provider'
import { SearchProvider } from '@/context/search-provider'
import { usePublicConfig } from '@/hooks/use-public-config'
import { Button } from '@/components/ui/button'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { ConfigDrawer } from '@/components/config-drawer'
import { InboxSSEStream, InboxUnreadButton } from '@/components/inbox-sse'
import { LanguageSwitch } from '@/components/language-switch'
import { AppSidebar } from '@/components/layout/app-sidebar'
import { LockScreenOverlay } from '@/components/lock-screen'
import { NoticeBell } from '@/components/notice-bell'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { SkipToMain } from '@/components/skip-to-main'
import { ThemeSwitch } from '@/components/theme-switch'
import { WatermarkOverlay } from '@/components/watermark'
import { Header } from './header'
import { TabsBar } from './tabs-bar'

type AuthenticatedLayoutProps = {
  children?: React.ReactNode
}

function parsePersistedLocked(raw: string | null): boolean | undefined {
  if (!raw) return undefined
  try {
    const parsed = JSON.parse(raw) as { state?: { locked?: boolean } }
    return typeof parsed?.state?.locked === 'boolean'
      ? parsed.state.locked
      : undefined
  } catch {
    return undefined
  }
}

function Breadcrumb() {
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
  const matchPath =
    loc.pathname === '/embed' && loc.embedUrl
      ? `iframe:${loc.embedUrl}`
      : loc.pathname
  const menus = useAuthStore((s) => s.menus)
  // 在菜单树中找到当前路径的祖先链
  const trail: string[] = []
  const find = (items: typeof menus, acc: string[]): boolean => {
    for (const m of items) {
      const next = [...acc, translateMenu(m.title, m.i18nKey)]
      if ((m.type === 'menu' || m.type === 'link') && m.path === matchPath) {
        trail.push(...next)
        return true
      }
      if (m.children?.length && find(m.children, next)) return true
    }
    return false
  }
  find(menus, [])
  if (trail.length === 0) {
    trail.push(loc.pathname === '/profile' ? t('nav.profile') : t('nav.home'))
  }
  return (
    <nav className='hidden items-center gap-1 text-sm text-muted-foreground md:flex'>
      {trail.map((label, i) => (
        <span
          key={i}
          className={cn(
            i === trail.length - 1 && 'font-medium text-foreground'
          )}
        >
          {i > 0 && <span className='mx-1'>/</span>}
          {label}
        </span>
      ))}
    </nav>
  )
}

function PageOutlet() {
  const pathname = useLocation({ select: (l) => l.pathname })
  const refreshKey = useTabsStore((s) => s.refreshKeys[pathname] ?? 0)
  // key 变化时页面重新挂载（标签“刷新”）
  return <Outlet key={`${pathname}#${refreshKey}`} />
}

function FullscreenToggle() {
  const { t } = useTranslation()
  const [isFullscreen, setIsFullscreen] = useState(false)

  useEffect(() => {
    const sync = () => setIsFullscreen(!!document.fullscreenElement)
    document.addEventListener('fullscreenchange', sync)
    return () => document.removeEventListener('fullscreenchange', sync)
  }, [])

  const toggle = () => {
    if (!document.fullscreenElement) {
      void document.documentElement.requestFullscreen?.().catch(() => {
        // 浏览器策略拒绝全屏时忽略
      })
    } else {
      void document.exitFullscreen?.().catch(() => {
        // 退出全屏失败时忽略
      })
    }
  }

  return (
    <Button
      variant='ghost'
      size='icon'
      className='scale-95 rounded-full'
      title={isFullscreen ? t('nav.exitFullscreen') : t('nav.enterFullscreen')}
      aria-label={
        isFullscreen ? t('nav.exitFullscreen') : t('nav.enterFullscreen')
      }
      onClick={toggle}
    >
      {isFullscreen ? (
        <Minimize2 className='size-4' />
      ) : (
        <Maximize2 className='size-4' />
      )}
    </Button>
  )
}

function DemoModeBanner({ enabled }: { enabled: boolean }) {
  const { t } = useTranslation()
  const [dismissed, setDismissed] = useState(false)
  if (!enabled || dismissed) return null
  return (
    <div
      role='status'
      className='flex items-center justify-between gap-2 bg-sky-500/15 px-4 py-1.5 text-xs text-sky-900 dark:text-sky-200'
    >
      <span className='flex items-center gap-1.5'>
        <ShieldAlert className='size-3.5 shrink-0' />
        <span>{t('auth.demoModeBanner')}</span>
      </span>
      <Button
        size='icon'
        variant='ghost'
        className='size-6 shrink-0 text-current hover:bg-sky-500/15'
        title={t('auth.dismissBanner')}
        aria-label={t('auth.dismissBanner')}
        onClick={() => setDismissed(true)}
      >
        <X className='size-3.5' />
      </Button>
    </div>
  )
}

function ImpersonateBanner() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const me = useAuthStore((s) => s.me)
  const hasReturnTokens = hasImpersonateReturnTokens()
  const isImpersonated = Boolean(me?.impersonated || hasReturnTokens)
  if (!isImpersonated || !me) return null

  const exitImpersonate = async () => {
    const ok = await exitImpersonation(qc)
    if (ok) {
      toast.success(t('tenant.tenants.impersonateExited'))
      void navigate({ to: '/tenant/tenants', replace: true })
    } else {
      toast.error(t('auth.sessionExpired'))
      void navigate({ to: '/sign-in', replace: true })
    }
  }

  const signOut = async () => {
    try {
      await authApi.logout()
    } catch {
      // 会话可能已失效，忽略
    }
    clearSessionState(qc)
    void navigate({ to: '/sign-in', replace: true })
  }

  return (
    <div className='flex items-center justify-between gap-2 bg-amber-500/15 px-4 py-1.5 text-xs text-amber-900 dark:text-amber-200'>
      <span>
        {t('tenant.tenants.impersonatingBanner', { name: me.tenant.name })}
      </span>
      {hasReturnTokens ? (
        <Button
          size='sm'
          variant='outline'
          className='h-6 px-2 text-xs'
          onClick={() => void exitImpersonate()}
        >
          {t('tenant.tenants.exitImpersonate')}
        </Button>
      ) : (
        <Button
          size='sm'
          variant='outline'
          className='h-6 px-2 text-xs'
          onClick={() => void signOut()}
        >
          {t('nav.signOut')}
        </Button>
      )}
    </div>
  )
}

export function AuthenticatedLayout({ children }: AuthenticatedLayoutProps) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const locked = useUIPrefsStore((s) => s.locked)
  const me = useAuthStore((s) => s.me)
  const { data: publicConfig } = usePublicConfig()
  const defaultOpen = getCookie('sidebar_state') !== 'false'
  const isImpersonated = Boolean(
    me?.impersonated || hasImpersonateReturnTokens()
  )
  const navigateRef = useRef(navigate)
  useEffect(() => {
    navigateRef.current = navigate
  })

  // 同步当前租户生效的系统显示名称至浏览器标题栏
  useEffect(() => {
    const title = publicConfig?.appName?.trim()
    if (title) document.title = title
  }, [publicConfig?.appName])

  // 若通过已有本地令牌刷新进入页面且尚未记录跨标签页会话身份，补写一次基准身份（不覆盖已有值）
  useEffect(() => {
    if (me && tokenStorage.getAccess() && !tokenStorage.getSessionIdentity()) {
      tokenStorage.setSessionIdentity(me.tenant.id, me.user.id)
    }
  }, [me])

  // 跨标签页安全同步：
  // (a) 令牌清空 / localStorage.clear -> 立即清理会话并跳转登录页，杜绝锁屏被登出解锁暴露原页面；
  // (b) sessionIdentity 变化（另一标签页切换账号/登录他人/切换租户视角）-> 仅重置本页内存态（不动新标签页令牌），锁屏时跳登录页否则刷新重载；
  // (c) UI 偏好变更且 locked 从 true -> false 时，仅当当前活跃 sessionIdentity 与本页 me 一致才允许解锁。
  useEffect(() => {
    const onStorage = (e: StorageEvent) => {
      if (
        (e.key === ACCESS_TOKEN_KEY && !e.newValue) ||
        (e.key === null && !tokenStorage.getAccess())
      ) {
        clearSessionState(qc)
        void navigateRef.current({ to: '/sign-in', replace: true })
        return
      }

      if (e.key === SESSION_IDENTITY_KEY) {
        const currentMe = useAuthStore.getState().me
        if (!e.newValue) {
          clearSessionState(qc)
          void navigateRef.current({ to: '/sign-in', replace: true })
          return
        }
        const sameIdentity =
          currentMe &&
          matchesSessionIdentity(
            e.newValue,
            currentMe.tenant.id,
            currentMe.user.id
          )
        if (e.oldValue === null && sameIdentity) return
        const wasLocked = useUIPrefsStore.getState().locked
        if (!sameIdentity || wasLocked) {
          resetInMemorySessionState(qc)
          if (wasLocked) {
            void navigateRef.current({ to: '/sign-in', replace: true })
          } else {
            browserNav.reload()
          }
        }
        return
      }

      if (e.key === UI_PREFS_STORAGE_KEY || e.key === null) {
        const wasLocked = useUIPrefsStore.getState().locked
        const nextLocked = parsePersistedLocked(
          e.key === UI_PREFS_STORAGE_KEY
            ? e.newValue
            : localStorage.getItem(UI_PREFS_STORAGE_KEY)
        )
        if (wasLocked && nextLocked === false) {
          if (!tokenStorage.getAccess()) {
            clearSessionState(qc)
            void navigateRef.current({ to: '/sign-in', replace: true })
            return
          }
          const currentMe = useAuthStore.getState().me
          const activeIdentity = tokenStorage.getSessionIdentity()
          if (
            !currentMe ||
            !matchesSessionIdentity(
              activeIdentity,
              currentMe.tenant.id,
              currentMe.user.id
            )
          ) {
            resetInMemorySessionState(qc)
            void navigateRef.current({ to: '/sign-in', replace: true })
            return
          }
        }
        void useUIPrefsStore.persist.rehydrate()
      }
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [qc])

  // 登出或跨标签页切换账号期间 me 已被清空，立即卸载受保护页面树，杜绝跳转前 DOM 暴露
  if (!me) return null

  return (
    <>
      <InboxSSEStream />
      {locked ? (
        <>
          <WatermarkOverlay />
          <LockScreenOverlay />
        </>
      ) : (
        <SearchProvider>
          <LayoutProvider>
            <SidebarProvider defaultOpen={defaultOpen}>
              <SkipToMain />
              <AppSidebar />
              <SidebarInset
                className={cn(
                  '@container/content',
                  'has-data-[layout=fixed]:h-svh',
                  'peer-data-[variant=inset]:has-data-[layout=fixed]:h-[calc(100svh-(var(--spacing)*4))]'
                )}
              >
                <Header fixed>
                  <Breadcrumb />
                  <div className='ms-auto flex items-center gap-2'>
                    <Search placeholder={t('nav.searchMenu')} />
                    <NoticeBell />
                    <InboxUnreadButton />
                    {!isImpersonated && (
                      <Button
                        variant='ghost'
                        size='icon'
                        className='scale-95 rounded-full'
                        title={t('nav.lockScreen')}
                        aria-label={t('nav.lockScreen')}
                        onClick={() =>
                          useUIPrefsStore.getState().setLocked(true)
                        }
                      >
                        <Lock className='size-4' />
                      </Button>
                    )}
                    <FullscreenToggle />
                    <LanguageSwitch />
                    <ThemeSwitch />
                    <ConfigDrawer />
                    <ProfileDropdown />
                  </div>
                </Header>
                <DemoModeBanner enabled={Boolean(publicConfig?.demoMode)} />
                <ImpersonateBanner />
                <TabsBar />
                {children ?? <PageOutlet />}
              </SidebarInset>
              <WatermarkOverlay />
            </SidebarProvider>
          </LayoutProvider>
        </SearchProvider>
      )}
    </>
  )
}
