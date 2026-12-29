import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { tokenStorage } from '@/lib/token'
import { AuthenticatedLayout } from '@/components/layout/authenticated-layout'

/**
 * 登录后页面的路由守卫：
 * 1. 没有令牌 -> 登录页
 * 2. 首次进入时加载当前用户与菜单
 * 3. 路径不在用户菜单中 -> 403
 */
export const Route = createFileRoute('/_authenticated')({
  beforeLoad: async ({ location }) => {
    if (!tokenStorage.getAccess()) {
      throw redirect({ to: '/sign-in', search: { redirect: location.href } })
    }
    const store = useAuthStore.getState()
    if (!store.loaded) {
      try {
        await store.load()
      } catch {
        store.reset()
        throw redirect({ to: '/sign-in', search: { redirect: location.href } })
      }
    }
    if (!useAuthStore.getState().canAccess(location.pathname)) {
      throw redirect({ to: '/403' })
    }
  },
  component: AuthenticatedLayout,
})
