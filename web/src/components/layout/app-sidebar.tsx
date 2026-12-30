import { useState } from 'react'
import { ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { useLayout } from '@/context/layout-provider'
import { usePublicConfig } from '@/hooks/use-public-config'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
} from '@/components/ui/sidebar'
import { menusToNavGroups } from './menu-utils'
import { NavGroup } from './nav-group'
import { NavUser } from './nav-user'

export function AppSidebar() {
  useTranslation()
  const { collapsible, variant } = useLayout()
  const menus = useAuthStore((s) => s.menus)
  const me = useAuthStore((s) => s.me)
  const { data: cfg } = usePublicConfig()
  const groups = menusToNavGroups(menus)
  const [failedLogoUrl, setFailedLogoUrl] = useState('')
  const logoUrl = cfg?.params?.['sys.app.logo']?.trim() || ''
  const showLogo = Boolean(logoUrl && logoUrl !== failedLogoUrl)

  return (
    <Sidebar collapsible={collapsible} variant={variant}>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              size='lg'
              className='cursor-default hover:bg-transparent'
            >
              {showLogo ? (
                <img
                  src={logoUrl}
                  alt={cfg?.appName ?? 'Logo'}
                  onError={() => setFailedLogoUrl(logoUrl)}
                  className='aspect-square size-8 shrink-0 rounded-lg object-contain'
                />
              ) : (
                <div className='flex aspect-square size-8 items-center justify-center rounded-lg bg-sidebar-primary text-sidebar-primary-foreground'>
                  <ShieldCheck className='size-4' />
                </div>
              )}
              <div className='grid flex-1 text-start text-sm leading-tight'>
                <span className='truncate font-semibold'>
                  {cfg?.appName ?? 'RBAC Admin'}
                </span>
                <span className='truncate text-xs text-muted-foreground'>
                  {cfg?.tenantEnabled && me
                    ? me.tenant.name
                    : cfg?.version
                      ? `v${cfg.version}`
                      : ''}
                </span>
              </div>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        {groups.map((g) => (
          <NavGroup key={g.title} {...g} />
        ))}
      </SidebarContent>
      <SidebarFooter>
        <NavUser />
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}
