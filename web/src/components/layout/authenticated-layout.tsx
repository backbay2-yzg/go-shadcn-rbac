import { Outlet, useLocation } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { useTabsStore } from '@/stores/tabs-store'
import { getCookie } from '@/lib/cookies'
import { cn } from '@/lib/utils'
import { LayoutProvider } from '@/context/layout-provider'
import { SearchProvider } from '@/context/search-provider'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { AppSidebar } from '@/components/layout/app-sidebar'
import { ConfigDrawer } from '@/components/config-drawer'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { SkipToMain } from '@/components/skip-to-main'
import { ThemeSwitch } from '@/components/theme-switch'
import { Header } from './header'
import { TabsBar } from './tabs-bar'

type AuthenticatedLayoutProps = {
  children?: React.ReactNode
}

function Breadcrumb() {
  const pathname = useLocation({ select: (l) => l.pathname })
  const menus = useAuthStore((s) => s.menus)
  // 在菜单树中找到当前路径的祖先链
  const trail: string[] = []
  const find = (items: typeof menus, acc: string[]): boolean => {
    for (const m of items) {
      const next = [...acc, m.title]
      if (m.type === 'menu' && m.path === pathname) {
        trail.push(...next)
        return true
      }
      if (m.children?.length && find(m.children, next)) return true
    }
    return false
  }
  find(menus, [])
  if (trail.length === 0) trail.push(pathname === '/profile' ? '个人中心' : '首页')
  return (
    <nav className='hidden items-center gap-1 text-sm text-muted-foreground md:flex'>
      {trail.map((t, i) => (
        <span key={i} className={cn(i === trail.length - 1 && 'font-medium text-foreground')}>
          {i > 0 && <span className='mx-1'>/</span>}
          {t}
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

export function AuthenticatedLayout({ children }: AuthenticatedLayoutProps) {
  const defaultOpen = getCookie('sidebar_state') !== 'false'
  return (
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
                <Search placeholder='搜索菜单' />
                <ThemeSwitch />
                <ConfigDrawer />
                <ProfileDropdown />
              </div>
            </Header>
            <TabsBar />
            {children ?? <PageOutlet />}
          </SidebarInset>
        </SidebarProvider>
      </LayoutProvider>
    </SearchProvider>
  )
}
