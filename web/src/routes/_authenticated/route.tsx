import { createFileRoute, redirect } from '@tanstack/react-router'
import { i18n } from '@/i18n'
import { toast } from 'sonner'
import { ApiError, isSessionExpiredError } from '@/api/client'
import { useAuthStore } from '@/stores/auth-store'
import {
  buildSignInSearch,
  clearSessionState,
  SESSION_EXPIRED_TOAST_ID,
} from '@/lib/session'
import { tokenStorage } from '@/lib/token'
import { AuthenticatedLayout } from '@/components/layout/authenticated-layout'

/**
 * 登录后页面的路由守卫：
 * 1. 没有令牌 -> 登录页
 * 2. 首次进入时加载当前用户与菜单（由本守卫统一接管 401 重定向，避免与拦截器双头跳转）
 * 3. 路径不在用户菜单中 -> 403
 */
export const Route = createFileRoute('/_authenticated')({
  beforeLoad: async ({ context, location }) => {
    if (!tokenStorage.getAccess()) {
      throw redirect({
        to: '/sign-in',
        search: buildSignInSearch(location.href),
        replace: true,
      })
    }
    const store = useAuthStore.getState()
    if (!store.loaded) {
      try {
        await store.load({ skipUnauthorized: true })
      } catch (err) {
        const hadToken = Boolean(tokenStorage.getAccess())
        clearSessionState(context.queryClient)
        if (hadToken) {
          if (isSessionExpiredError(err)) {
            toast.error(i18n.t('auth.sessionExpired'), {
              id: SESSION_EXPIRED_TOAST_ID,
            })
          } else if (err instanceof ApiError && err.message) {
            toast.error(err.message)
          }
        }
        throw redirect({
          to: '/sign-in',
          search: buildSignInSearch(location.href),
          replace: true,
        })
      }
    }
    const curUser = useAuthStore.getState().me?.user
    if (
      (curUser?.mustChangePwd || curUser?.mfaSetupRequired) &&
      location.pathname !== '/profile'
    ) {
      throw redirect({ to: '/profile' })
    }
    if (!useAuthStore.getState().canAccess(location.pathname)) {
      throw redirect({ to: '/403' })
    }
  },
  component: AuthenticatedLayout,
})
