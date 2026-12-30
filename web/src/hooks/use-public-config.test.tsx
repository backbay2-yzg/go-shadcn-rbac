import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { publicApi } from '@/api'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import type { CurrentUser, PublicConfig } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { AuthLayout } from '@/features/auth/auth-layout'
import { useFeature, usePublicConfig } from './use-public-config'

function FeatureProbe({ name }: { name: string }) {
  const enabled = useFeature(name)
  return <div data-testid='probe'>{enabled ? 'on' : 'off'}</div>
}

function ConfigProbe({ tenantCode }: { tenantCode?: string }) {
  const { data } = usePublicConfig(tenantCode)
  return <div data-testid='app-name'>{data?.appName ?? ''}</div>
}

function makeCurrentUser(tenant: CurrentUser['tenant']): CurrentUser {
  return {
    user: {
      id: '10',
      username: 'tester',
      nickname: 'Tester',
      email: '',
      phone: '',
      avatar: '',
      gender: 0,
      locale: 'zh-CN',
      timezone: 'UTC',
      deptId: '1',
      deptName: 'Root',
      mustChangePwd: false,
    },
    tenant,
    roles: ['tenant_admin'],
    permissions: ['*'],
    isSuperAdmin: tenant.isPlatform,
  }
}

async function renderProbe(name: string, config: PublicConfig) {
  vi.spyOn(publicApi, 'getPublicConfig').mockResolvedValue(config)
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return await render(
    <QueryClientProvider client={qc}>
      <FeatureProbe name={name} />
    </QueryClientProvider>
  )
}

describe('useFeature & usePublicConfig', () => {
  afterEach(() => {
    useAuthStore.getState().reset()
    document.title = 'RBAC Admin'
    vi.restoreAllMocks()
  })

  it('always returns true for empty feature names', async () => {
    const screen = await renderProbe('', {
      appName: 'RBAC Admin',
      version: '1.0.0',
      tenantEnabled: false,
      features: [],
      defaultLocale: 'zh-CN',
      supportedLocales: ['zh-CN', 'en-US'],
      params: {},
    })
    await expect.element(screen.getByTestId('probe')).toHaveTextContent('on')
  })

  it('returns true for enabled features (case-insensitive) and false for unknown features', async () => {
    const cfg: PublicConfig = {
      appName: 'RBAC Admin',
      version: '1.0.0',
      tenantEnabled: true,
      features: ['notice', 'tenant'],
      defaultLocale: 'zh-CN',
      supportedLocales: ['zh-CN', 'en-US'],
      params: {},
    }
    const enabledScreen = await renderProbe(' NOTICE ', cfg)
    await expect
      .element(enabledScreen.getByTestId('probe'))
      .toHaveTextContent('on')
    await enabledScreen.unmount()

    const unknownScreen = await renderProbe('job', cfg)
    await expect
      .element(unknownScreen.getByTestId('probe'))
      .toHaveTextContent('off')
  })

  it('recognizes tenant via tenantEnabled for backward compatibility', async () => {
    const screen = await renderProbe('tenant', {
      appName: 'RBAC Admin',
      version: '1.0.0',
      tenantEnabled: true,
      features: [],
      defaultLocale: 'zh-CN',
      supportedLocales: ['zh-CN', 'en-US'],
      params: {},
    })
    await expect.element(screen.getByTestId('probe')).toHaveTextContent('on')
  })

  it('requests current tenant code when logged into a non-platform tenant', async () => {
    useAuthStore.setState({
      me: makeCurrentUser({
        id: '2',
        code: 'test',
        name: 'test',
        isPlatform: false,
      }),
      menus: [],
      menuByPath: {},
      loaded: true,
    })
    const spy = vi.spyOn(publicApi, 'getPublicConfig').mockResolvedValue({
      appName: 'RBAC Admin1231313',
      version: '1.0.0',
      tenantEnabled: true,
      features: ['tenant'],
      defaultLocale: 'zh-CN',
      supportedLocales: ['zh-CN', 'en-US'],
      params: { 'sys.app.name': 'RBAC Admin1231313' },
    })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const screen = await render(
      <QueryClientProvider client={qc}>
        <ConfigProbe />
      </QueryClientProvider>
    )
    await expect
      .element(screen.getByTestId('app-name'))
      .toHaveTextContent('RBAC Admin1231313')
    expect(spy).toHaveBeenCalledWith({ code: 'test' })
  })

  it('omits host and code when logged into the platform tenant', async () => {
    useAuthStore.setState({
      me: makeCurrentUser({
        id: '1',
        code: 'platform',
        name: '平台租户',
        isPlatform: true,
      }),
      menus: [],
      menuByPath: {},
      loaded: true,
    })
    const spy = vi.spyOn(publicApi, 'getPublicConfig').mockResolvedValue({
      appName: 'RBAC Admin',
      version: '1.0.0',
      tenantEnabled: true,
      features: ['tenant'],
      defaultLocale: 'zh-CN',
      supportedLocales: ['zh-CN', 'en-US'],
      params: { 'sys.app.name': 'RBAC Admin' },
    })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const screen = await render(
      <QueryClientProvider client={qc}>
        <ConfigProbe />
      </QueryClientProvider>
    )
    await expect
      .element(screen.getByTestId('app-name'))
      .toHaveTextContent('RBAC Admin')
    expect(spy).toHaveBeenCalledWith(undefined)
  })

  it('passes host and explicit tenantCode before login and syncs document.title in AuthLayout', async () => {
    const spy = vi.spyOn(publicApi, 'getPublicConfig').mockResolvedValue({
      appName: 'Test Brand',
      version: '1.0.0',
      tenantEnabled: true,
      features: ['tenant'],
      defaultLocale: 'zh-CN',
      supportedLocales: ['zh-CN', 'en-US'],
      params: {
        'sys.app.name': 'Test Brand',
        'sys.login.subtitle': 'Welcome Test Tenant',
      },
    })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const screen = await render(
      <QueryClientProvider client={qc}>
        <AuthLayout tenantCode='test'>
          <div>Form</div>
        </AuthLayout>
      </QueryClientProvider>
    )
    await expect
      .element(screen.getByRole('heading', { name: 'Test Brand' }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Welcome Test Tenant'))
      .toBeInTheDocument()
    expect(spy).toHaveBeenCalledWith({
      host: window.location.host,
      code: 'test',
    })
    await vi.waitFor(() => expect(document.title).toBe('Test Brand'))
  })
})
