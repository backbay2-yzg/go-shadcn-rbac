import { useQuery } from '@tanstack/react-query'
import { ShieldCheck } from 'lucide-react'
import { publicApi } from '@/api'
import { useAuthStore } from '@/stores/auth-store'
import { useLayout } from '@/context/layout-provider'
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

function usePublicConfig() {
  return useQuery({
    queryKey: ['public-config'],
    queryFn: publicApi.getPublicConfig,
    staleTime: Infinity,
  })
}

export function AppSidebar() {
  const { collapsible, variant } = useLayout()
  const menus = useAuthStore((s) => s.menus)
  const me = useAuthStore((s) => s.me)
  const { data: cfg } = usePublicConfig()
  const groups = menusToNavGroups(menus)

  return (
    <Sidebar collapsible={collapsible} variant={variant}>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size='lg' className='cursor-default hover:bg-transparent'>
              <div className='flex aspect-square size-8 items-center justify-center rounded-lg bg-sidebar-primary text-sidebar-primary-foreground'>
                <ShieldCheck className='size-4' />
              </div>
              <div className='grid flex-1 text-start text-sm leading-tight'>
                <span className='truncate font-semibold'>{cfg?.appName ?? 'RBAC Admin'}</span>
                <span className='truncate text-xs text-muted-foreground'>
                  {cfg?.tenantEnabled && me ? me.tenant.name : `v${cfg?.version ?? ''}`}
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
