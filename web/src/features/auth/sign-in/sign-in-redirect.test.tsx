import { z } from 'zod'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRouteWithContext,
  createRoute,
  createRouter,
  Outlet,
  redirect,
  RouterProvider,
  useRouterState,
} from '@tanstack/react-router'
import { authApi, publicApi } from '@/api'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import type { CurrentUser, MenuItem, PublicConfig } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { sanitizeRedirect } from '@/lib/session'
import { tokenStorage } from '@/lib/token'
import { UserAuthForm } from './components/user-auth-form'

const samplePublicConfig: PublicConfig = {
  appName: 'RBAC Admin',
  version: '1.0.0',
  tenantEnabled: false,
  features: [],
  defaultLocale: 'zh-CN',
  supportedLocales: ['zh-CN', 'en-US'],
  params: {},
}

const sampleMe: CurrentUser = {
  user: {
    id: '1',
    username: 'admin',
    nickname: '管理员',
    email: '',
    phone: '',
    avatar: '',
    gender: 0,
    mustChangePwd: false,
    deptId: '1',
    deptName: '总公司',
    locale: 'zh-CN',
    timezone: 'Asia/Shanghai',
  },
  tenant: {
    id: '1',
    code: 'platform',
    name: '平台租户',
    isPlatform: true,
  },
  roles: ['super_admin'],
  permissions: ['*'],
  isSuperAdmin: true,
}

const sampleMenus: MenuItem[] = [
  {
    id: '10',
    parentId: '0',
    type: 'menu',
    title: '用户管理',
    i18nKey: '',
    path: '/system/users',
    icon: 'Users',
    sort: 1,
    visible: true,
    keepAlive: false,
    children: [],
  },
]

function LocationProbe({ label }: { label: string }) {
  const loc = useRouterState({
    select: (s) => ({
      pathname: s.location.pathname,
      href: s.location.href,
      search: s.location.search as Record<string, unknown>,
    }),
  })
  return (
    <div>
      <div data-testid='page-label'>{label}</div>
      <div data-testid='loc-pathname'>{loc.pathname}</div>
      <div data-testid='loc-href'>{loc.href}</div>
      <div data-testid='loc-page'>{String(loc.search.page ?? '')}</div>
    </div>
  )
}

function createTestRouter(initialEntry: string, queryClient: QueryClient) {
  const rootRoute = createRootRouteWithContext<{ queryClient: QueryClient }>()({
    component: () => <Outlet />,
  })

  const signInRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/sign-in',
    validateSearch: z.object({ redirect: z.string().optional() }),
    beforeLoad: ({ search }) => {
      const store = useAuthStore.getState()
      if (store.loaded && tokenStorage.getAccess()) {
        const target =
          store.me?.user.mustChangePwd || store.me?.user.mfaSetupRequired
            ? '/profile'
            : (sanitizeRedirect(search.redirect) ?? '/')
        throw redirect({ href: target, replace: true })
      }
    },
    component: function SignInTestPage() {
      const { redirect: redirectTo } = signInRoute.useSearch()
      return (
        <div>
          <div data-testid='page-label'>sign-in</div>
          <UserAuthForm redirectTo={redirectTo} />
        </div>
      )
    },
  })

  const homeRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/',
    component: () => <LocationProbe label='home' />,
  })

  const usersRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/system/users',
    component: () => <LocationProbe label='users' />,
  })

  const routeTree = rootRoute.addChildren([signInRoute, homeRoute, usersRoute])
  return createRouter({
    routeTree,
    context: { queryClient },
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
  })
}

describe('sign-in redirect integration', () => {
  beforeEach(() => {
    useAuthStore.getState().reset()
    tokenStorage.clear()
    vi.spyOn(publicApi, 'getPublicConfig').mockResolvedValue(samplePublicConfig)
    vi.spyOn(authApi, 'login').mockResolvedValue({
      accessToken: 'new-access',
      refreshToken: 'new-refresh',
      tokenType: 'Bearer',
      expiresIn: 3600,
      mustChangePwd: false,
    })
    vi.spyOn(authApi, 'getCurrentUser').mockResolvedValue(sampleMe)
    vi.spyOn(authApi, 'getCurrentMenus').mockResolvedValue(sampleMenus)
  })

  afterEach(() => {
    useAuthStore.getState().reset()
    tokenStorage.clear()
    vi.restoreAllMocks()
  })

  it('unwraps nested /sign-in?redirect=... and lands on target page on first sign-in', async () => {
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const router = createTestRouter(
      '/sign-in?redirect=%2Fsign-in%3Fredirect%3D%252Fsign-in%253Fredirect%253D%25252Fsystem%25252Fusers',
      qc
    )
    const screen = await render(
      <QueryClientProvider client={qc}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByTestId('page-label'))
      .toHaveTextContent('sign-in')
    await screen.getByLabelText(/账号|Username/i).fill('admin')
    await screen.getByLabelText(/密码|Password/i).fill('admin123')
    await screen.getByRole('button', { name: /登录|Sign in/i }).click()

    await expect
      .element(screen.getByTestId('page-label'))
      .toHaveTextContent('users')
    await expect
      .element(screen.getByTestId('loc-pathname'))
      .toHaveTextContent('/system/users')
  })

  it('preserves query parameters on redirect target after sign-in', async () => {
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const router = createTestRouter(
      '/sign-in?redirect=%2Fsystem%2Fusers%3Fpage%3D2',
      qc
    )
    const screen = await render(
      <QueryClientProvider client={qc}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )

    await screen.getByLabelText(/账号|Username/i).fill('admin')
    await screen.getByLabelText(/密码|Password/i).fill('admin123')
    await screen.getByRole('button', { name: /登录|Sign in/i }).click()

    await expect
      .element(screen.getByTestId('page-label'))
      .toHaveTextContent('users')
    await expect
      .element(screen.getByTestId('loc-pathname'))
      .toHaveTextContent('/system/users')
    await expect.element(screen.getByTestId('loc-page')).toHaveTextContent('2')
  })

  it('redirects already-loaded authenticated user away from /sign-in immediately', async () => {
    tokenStorage.set('valid-token', 'valid-refresh')
    useAuthStore.setState({
      me: sampleMe,
      menus: sampleMenus,
      menuByPath: { '/system/users': sampleMenus[0] },
      loaded: true,
    })

    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const router = createTestRouter('/sign-in?redirect=%2Fsystem%2Fusers', qc)
    const screen = await render(
      <QueryClientProvider client={qc}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByTestId('page-label'))
      .toHaveTextContent('users')
    await expect
      .element(screen.getByTestId('loc-pathname'))
      .toHaveTextContent('/system/users')
  })

  it('stays on /sign-in when localStorage has a token but memory session is not loaded', async () => {
    tokenStorage.set('stale-token', 'stale-refresh')
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const router = createTestRouter('/sign-in', qc)
    const screen = await render(
      <QueryClientProvider client={qc}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByTestId('page-label'))
      .toHaveTextContent('sign-in')
  })
})
