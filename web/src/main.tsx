import { StrictMode } from 'react'
import ReactDOM from 'react-dom/client'
import {
  MutationCache,
  QueryCache,
  QueryClient,
  QueryClientProvider,
} from '@tanstack/react-query'
import { RouterProvider, createRouter } from '@tanstack/react-router'
import { i18n } from '@/i18n'
import { toast } from 'sonner'
import { ApiError, onAccessRestriction, onUnauthorized } from '@/api/client'
import { useAuthStore } from '@/stores/auth-store'
import {
  buildSignInSearch,
  clearSessionState,
  isAuthRoutePath,
  SESSION_EXPIRED_TOAST_ID,
} from '@/lib/session'
import { DirectionProvider } from './context/direction-provider'
import { FontProvider } from './context/font-provider'
import { ThemeProvider } from './context/theme-provider'
// Generated Routes
import { routeTree } from './routeTree.gen'
// Styles
import './styles/index.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: (failureCount, error) => {
        // 业务错误（4xx）不重试
        if (
          error instanceof ApiError &&
          error.status >= 400 &&
          error.status < 500
        )
          return false
        return failureCount < 2
      },
      refetchOnWindowFocus: false,
      staleTime: 10 * 1000,
    },
  },
  queryCache: new QueryCache({
    onError: (error, query) => {
      if (query.meta?.silent) return
      if (error instanceof ApiError && error.status !== 401) {
        toast.error(error.message)
      }
    },
  }),
  mutationCache: new MutationCache({
    onError: (error, _vars, _ctx, mutation) => {
      // 声明了 meta.silent 的 mutation 自行处理错误（如表单回填字段错误）
      if (mutation.meta?.silent) return
      if (error instanceof ApiError && error.status !== 401) {
        toast.error(error.errors[0]?.message || error.message)
      }
    },
  }),
})

// Create a new router instance
const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: 'intent',
  defaultPreloadStaleTime: 0,
})

// 登录失效：清空状态并跳转登录页（单一去重出口，已在认证页时不再套娃跳转）
let redirecting = false
onUnauthorized(() => {
  clearSessionState(queryClient)
  if (redirecting || isAuthRoutePath(router.history.location.pathname)) return
  redirecting = true
  toast.error(i18n.t('auth.sessionExpired'), { id: SESSION_EXPIRED_TOAST_ID })
  const search = buildSignInSearch(router.history.location.href)
  void router
    .navigate({ to: '/sign-in', search, replace: true })
    .finally(() => {
      redirecting = false
    })
})

// 运行时强约束（会话中途触发 40303 强制改密或 40304 强制 MFA）：同步 authStore 并引导至 /profile
let restrictionSyncing = false
onAccessRestriction(() => {
  if (restrictionSyncing || isAuthRoutePath(router.history.location.pathname)) {
    return
  }
  restrictionSyncing = true
  void useAuthStore
    .getState()
    .load({ skipUnauthorized: true })
    .catch(() => {
      // 忽略刷新错误，由路由守卫与后续拦截器兜底
    })
    .finally(() => {
      restrictionSyncing = false
      const u = useAuthStore.getState().me?.user
      if (
        (u?.mustChangePwd || u?.mfaSetupRequired) &&
        router.history.location.pathname !== '/profile'
      ) {
        void router.navigate({ to: '/profile', replace: true })
      }
    })
})

// Register the router instance for type safety
declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}

declare module '@tanstack/react-query' {
  interface Register {
    queryMeta: { silent?: boolean }
    mutationMeta: { silent?: boolean }
  }
}

// Render the app
const rootElement = document.getElementById('root')!
if (!rootElement.innerHTML) {
  const root = ReactDOM.createRoot(rootElement)
  root.render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <ThemeProvider>
          <FontProvider>
            <DirectionProvider>
              <RouterProvider router={router} />
            </DirectionProvider>
          </FontProvider>
        </ThemeProvider>
      </QueryClientProvider>
    </StrictMode>
  )
}
