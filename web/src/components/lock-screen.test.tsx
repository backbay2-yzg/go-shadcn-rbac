import { type ReactNode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { CurrentUser } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { UI_PREFS_STORAGE_KEY, useUIPrefsStore } from '@/stores/ui-prefs-store'
import { browserNav, IMPERSONATE_STORAGE_KEY } from '@/lib/session'
import {
  ACCESS_TOKEN_KEY,
  SESSION_IDENTITY_KEY,
  tokenStorage,
} from '@/lib/token'
import { DirectionProvider } from '@/context/direction-provider'
import { ThemeProvider } from '@/context/theme-provider'
import { AuthenticatedLayout } from './layout/authenticated-layout'
import { LockScreenOverlay } from './lock-screen'

const mocks = vi.hoisted(() => ({
  navigate: vi.fn(),
  verifyPassword: vi.fn(),
  logout: vi.fn(),
  getCurrentUser: vi.fn(),
  getCurrentMenus: vi.fn(),
  demoMode: false,
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => mocks.navigate,
    useLocation: (opts?: {
      select?: (l: {
        pathname: string
        search: Record<string, unknown>
      }) => unknown
    }) => {
      const loc = { pathname: '/', search: {} }
      return opts?.select ? opts.select(loc) : loc
    },
    Link: ({ children, ...rest }: { children: ReactNode; to?: string }) => (
      <a href={typeof rest.to === 'string' ? rest.to : '#'}>{children}</a>
    ),
    Outlet: () => <div data-testid='protected-outlet'>Protected Outlet</div>,
  }
})

vi.mock('@/hooks/use-public-config', () => ({
  useFeature: () => false,
  usePublicConfig: () => ({
    data: {
      appName: 'RBAC Admin',
      version: '1.0.0',
      tenantEnabled: true,
      demoMode: mocks.demoMode,
      features: [],
      params: {},
    },
  }),
}))

vi.mock('@/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api')>()
  return {
    ...actual,
    authApi: {
      ...actual.authApi,
      verifyPassword: mocks.verifyPassword,
      logout: mocks.logout,
      getCurrentUser: mocks.getCurrentUser,
      getCurrentMenus: mocks.getCurrentMenus,
    },
  }
})

function makeMe(tenantName = 'Acme Tenant', isPlatform = false): CurrentUser {
  return {
    user: {
      id: '200',
      username: 'bob',
      nickname: 'Bob',
      email: 'bob@example.com',
      phone: '',
      avatar: '',
      gender: 0,
      locale: 'en-US',
      timezone: 'UTC',
      mustChangePwd: false,
      deptId: '0',
      deptName: '',
    },
    tenant: {
      id: isPlatform ? '1' : '2',
      code: isPlatform ? 'platform' : 'acme',
      name: tenantName,
      isPlatform,
    },
    roles: ['tenant_admin'],
    permissions: ['*'],
    isSuperAdmin: isPlatform,
  }
}

describe('LockScreenOverlay & AuthenticatedLayout lock/impersonation UX', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    mocks.demoMode = false
    await setAppLocale('en-US')
    sessionStorage.clear()
    localStorage.clear()
    tokenStorage.set('impersonated-access', 'impersonated-refresh')
    tokenStorage.setSessionIdentity('2', '200')
    useUIPrefsStore.setState({ locked: false, watermark: false })
    useAuthStore.setState({
      me: makeMe(),
      menus: [],
      menuByPath: {},
      loaded: true,
    })
    mocks.verifyPassword.mockResolvedValue(null)
    mocks.logout.mockResolvedValue(null)
    mocks.getCurrentUser.mockResolvedValue(makeMe('Platform', true))
    mocks.getCurrentMenus.mockResolvedValue([])
  })

  afterEach(() => {
    vi.restoreAllMocks()
    sessionStorage.clear()
    localStorage.clear()
    tokenStorage.clear()
    useUIPrefsStore.setState({ locked: false, watermark: false })
    useAuthStore.setState({
      me: null,
      menus: [],
      menuByPath: {},
      loaded: false,
    })
  })

  it('shows OAuth hint and unlocks via verifyPassword in normal mode', async () => {
    useUIPrefsStore.setState({ locked: true })
    const qc = new QueryClient()

    const screen = await render(
      <QueryClientProvider client={qc}>
        <LockScreenOverlay />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText(/OAuth-only users without a local password/i))
      .toBeInTheDocument()

    await userEvent.fill(screen.getByPlaceholder('Enter password'), 'secret123')
    await userEvent.click(screen.getByRole('button', { name: 'Unlock' }))

    await vi.waitFor(() =>
      expect(mocks.verifyPassword).toHaveBeenCalledWith({
        password: 'secret123',
      })
    )
    expect(useUIPrefsStore.getState().locked).toBe(false)
  })

  it('shows Exit Impersonate instead of password form when locked while impersonating', async () => {
    sessionStorage.setItem(
      IMPERSONATE_STORAGE_KEY,
      JSON.stringify({ access: 'admin-access', refresh: 'admin-refresh' })
    )
    useUIPrefsStore.setState({ locked: true })
    const qc = new QueryClient()

    const screen = await render(
      <QueryClientProvider client={qc}>
        <LockScreenOverlay />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText(/currently impersonating a tenant/i))
      .toBeInTheDocument()
    await expect
      .element(screen.getByPlaceholder('Enter password'))
      .not.toBeInTheDocument()

    await userEvent.click(
      screen.getByRole('button', { name: 'Return to Platform' })
    )

    await vi.waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({
        to: '/tenant/tenants',
        replace: true,
      })
    )
    expect(mocks.logout).toHaveBeenCalledTimes(1)
    expect(tokenStorage.getAccess()).toBe('admin-access')
    expect(sessionStorage.getItem(IMPERSONATE_STORAGE_KEY)).toBeNull()
    expect(useUIPrefsStore.getState().locked).toBe(false)
  })

  it('AuthenticatedLayout hides lock button while impersonating and syncs lock state on cross-tab storage event', async () => {
    sessionStorage.setItem(
      IMPERSONATE_STORAGE_KEY,
      JSON.stringify({ access: 'admin-access', refresh: 'admin-refresh' })
    )
    const qc = new QueryClient()

    const screen = await render(
      <QueryClientProvider client={qc}>
        <ThemeProvider>
          <DirectionProvider>
            <AuthenticatedLayout>
              <div>Sensitive Content</div>
            </AuthenticatedLayout>
          </DirectionProvider>
        </ThemeProvider>
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Sensitive Content'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Lock Screen' }))
      .not.toBeInTheDocument()

    localStorage.setItem(
      UI_PREFS_STORAGE_KEY,
      JSON.stringify({ state: { watermark: false, locked: true }, version: 0 })
    )
    window.dispatchEvent(
      new StorageEvent('storage', { key: UI_PREFS_STORAGE_KEY })
    )

    await expect
      .element(screen.getByText('Sensitive Content'))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByText(/currently impersonating a tenant/i))
      .toBeInTheDocument()
  })

  it('prevents lock-screen bypass when another tab signs out (clears access token)', async () => {
    useUIPrefsStore.setState({ locked: true })
    const qc = new QueryClient()

    const screen = await render(
      <QueryClientProvider client={qc}>
        <ThemeProvider>
          <DirectionProvider>
            <AuthenticatedLayout>
              <div>Sensitive Content</div>
            </AuthenticatedLayout>
          </DirectionProvider>
        </ThemeProvider>
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Sensitive Content'))
      .not.toBeInTheDocument()

    localStorage.removeItem(ACCESS_TOKEN_KEY)
    window.dispatchEvent(
      new StorageEvent('storage', { key: ACCESS_TOKEN_KEY, newValue: null })
    )

    await vi.waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({
        to: '/sign-in',
        replace: true,
      })
    )
    expect(useAuthStore.getState().me).toBeNull()
  })

  it('refuses cross-tab unlock when another tab signs in as a different user without wiping new tokens', async () => {
    useUIPrefsStore.setState({ locked: true })
    const qc = new QueryClient()

    const screen = await render(
      <QueryClientProvider client={qc}>
        <ThemeProvider>
          <DirectionProvider>
            <AuthenticatedLayout>
              <div>Sensitive User A DOM</div>
            </AuthenticatedLayout>
          </DirectionProvider>
        </ThemeProvider>
      </QueryClientProvider>
    )

    // Simulate Tab B signing in as User B (tenant 2, user 999)
    tokenStorage.set('user-b-access', 'user-b-refresh')
    const userBIdentity = '2:999:1735550000000'
    localStorage.setItem(SESSION_IDENTITY_KEY, userBIdentity)
    const unlockedPayload = JSON.stringify({
      state: { watermark: false, locked: false },
      version: 0,
    })
    localStorage.setItem(UI_PREFS_STORAGE_KEY, unlockedPayload)

    // Even if UI_PREFS_STORAGE_KEY arrives first, Tab A must refuse unlock and keep Tab B tokens intact
    window.dispatchEvent(
      new StorageEvent('storage', {
        key: UI_PREFS_STORAGE_KEY,
        newValue: unlockedPayload,
      })
    )

    await vi.waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({
        to: '/sign-in',
        replace: true,
      })
    )
    expect(useAuthStore.getState().me).toBeNull()
    expect(tokenStorage.getAccess()).toBe('user-b-access')
    expect(tokenStorage.getRefresh()).toBe('user-b-refresh')
    await expect
      .element(screen.getByText('Sensitive User A DOM'))
      .not.toBeInTheDocument()
  })

  it('reloads unlocked sibling tab when sessionIdentity changes across tabs without clearing new tokens', async () => {
    const reloadSpy = vi
      .spyOn(browserNav, 'reload')
      .mockImplementation(() => {})
    const qc = new QueryClient()

    await render(
      <QueryClientProvider client={qc}>
        <ThemeProvider>
          <DirectionProvider>
            <AuthenticatedLayout>
              <div>Unlocked Content</div>
            </AuthenticatedLayout>
          </DirectionProvider>
        </ThemeProvider>
      </QueryClientProvider>
    )

    tokenStorage.set('other-tenant-access', 'other-tenant-refresh')
    localStorage.setItem(SESSION_IDENTITY_KEY, '3:301:1735550000001')
    window.dispatchEvent(
      new StorageEvent('storage', {
        key: SESSION_IDENTITY_KEY,
        newValue: '3:301:1735550000001',
      })
    )

    await vi.waitFor(() => expect(reloadSpy).toHaveBeenCalledTimes(1))
    expect(useAuthStore.getState().me).toBeNull()
    expect(tokenStorage.getAccess()).toBe('other-tenant-access')
  })

  it('hides password form and shows Sign Out when me.impersonated is true without return tokens', async () => {
    useAuthStore.setState({
      me: { ...makeMe(), impersonated: true },
      menus: [],
      menuByPath: {},
      loaded: true,
    })
    useUIPrefsStore.setState({ locked: true })
    const qc = new QueryClient()

    const screen = await render(
      <QueryClientProvider client={qc}>
        <LockScreenOverlay />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText(/currently impersonating a tenant/i))
      .toBeInTheDocument()
    await expect
      .element(screen.getByPlaceholder('Enter password'))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Return to Platform' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Sign Out' }))
      .toBeInTheDocument()
  })

  it('AuthenticatedLayout shows impersonation banner with Sign Out and hides Lock Screen button on sibling impersonated tab', async () => {
    useAuthStore.setState({
      me: { ...makeMe('Beta Corp'), impersonated: true },
      menus: [],
      menuByPath: {},
      loaded: true,
    })
    const qc = new QueryClient()

    const screen = await render(
      <QueryClientProvider client={qc}>
        <ThemeProvider>
          <DirectionProvider>
            <AuthenticatedLayout>
              <div>Sibling Tab Content</div>
            </AuthenticatedLayout>
          </DirectionProvider>
        </ThemeProvider>
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText(/Viewing as tenant "Beta Corp"/i))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Lock Screen' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'Return to Platform' }))
      .not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Sign Out' }))
    await vi.waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({
        to: '/sign-in',
        replace: true,
      })
    )
    expect(mocks.logout).toHaveBeenCalledTimes(1)
  })

  it('ignores initial SESSION_IDENTITY_KEY backfill (oldValue === null) on locked sibling tab but kicks on real re-login', async () => {
    useUIPrefsStore.setState({ locked: true })
    const qc = new QueryClient()

    await render(
      <QueryClientProvider client={qc}>
        <ThemeProvider>
          <DirectionProvider>
            <AuthenticatedLayout>
              <div>Locked Sibling Content</div>
            </AuthenticatedLayout>
          </DirectionProvider>
        </ThemeProvider>
      </QueryClientProvider>
    )

    // Initial legacy backfill from another tab with the exact same identity must not kick this locked tab
    window.dispatchEvent(
      new StorageEvent('storage', {
        key: SESSION_IDENTITY_KEY,
        oldValue: null,
        newValue: '2:200:1735550000002',
      })
    )

    await new Promise((r) => setTimeout(r, 30))
    expect(mocks.navigate).not.toHaveBeenCalled()
    expect(useAuthStore.getState().me).not.toBeNull()
    expect(useUIPrefsStore.getState().locked).toBe(true)

    // A real re-login in another tab (oldValue !== null) must still redirect locked tab to /sign-in
    window.dispatchEvent(
      new StorageEvent('storage', {
        key: SESSION_IDENTITY_KEY,
        oldValue: '2:200:1735550000002',
        newValue: '2:200:1735550000009',
      })
    )

    await vi.waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({
        to: '/sign-in',
        replace: true,
      })
    )
    expect(useAuthStore.getState().me).toBeNull()
  })

  it('AuthenticatedLayout renders dismissible DemoModeBanner when publicConfig.demoMode is true', async () => {
    mocks.demoMode = true
    const qc = new QueryClient()

    const screen = await render(
      <QueryClientProvider client={qc}>
        <ThemeProvider>
          <DirectionProvider>
            <AuthenticatedLayout>
              <div>Demo Page</div>
            </AuthenticatedLayout>
          </DirectionProvider>
        </ThemeProvider>
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText(/Demo mode \(read-only protection\)/i))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Dismiss' }))

    await expect
      .element(screen.getByText(/Demo mode \(read-only protection\)/i))
      .not.toBeInTheDocument()
  })
})
