import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRouteWithContext,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import { publicApi } from '@/api'
import { setAppLocale } from '@/i18n'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { PublicConfig } from '@/api/types'
import { usePublicConfig } from '@/hooks/use-public-config'
import { UserAuthForm } from './components/user-auth-form'
import { WarmupStatusBanner } from './components/warmup-status-banner'
import { useBackendWarmup } from './use-backend-warmup'

const demoPublicConfig: PublicConfig = {
  appName: 'RBAC Demo',
  version: '1.0.0',
  tenantEnabled: false,
  demoMode: true,
  features: [],
  defaultLocale: 'zh-CN',
  supportedLocales: ['zh-CN', 'en-US'],
  params: {},
}

function WarmupHarness({ slowThresholdMs }: { slowThresholdMs: number }) {
  const { data, isFetching, isError, refetch } = usePublicConfig('', {
    silent: true,
    retry: false,
  })
  const warmup = useBackendWarmup({
    hasData: Boolean(data),
    isFetching,
    isError,
    refetch,
    slowThresholdMs,
  })
  return (
    <div>
      <div data-testid='warmup-phase'>{warmup.phase}</div>
      <WarmupStatusBanner
        phase={warmup.phase}
        elapsedSeconds={warmup.elapsedSeconds}
        onRetry={warmup.retry}
      />
    </div>
  )
}

function createAuthFormRouter(qc: QueryClient) {
  const rootRoute = createRootRouteWithContext<{ queryClient: QueryClient }>()({
    component: () => <Outlet />,
  })
  const signInRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/sign-in',
    component: () => <UserAuthForm />,
  })
  return createRouter({
    routeTree: rootRoute.addChildren([signInRoute]),
    context: { queryClient: qc },
    history: createMemoryHistory({ initialEntries: ['/sign-in'] }),
  })
}

describe('sign-in cold-start warmup and demo account UX', () => {
  beforeEach(async () => {
    await setAppLocale('en-US')
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('stays silent when backend responds quickly', async () => {
    vi.spyOn(publicApi, 'getPublicConfig').mockResolvedValue(demoPublicConfig)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const screen = await render(
      <QueryClientProvider client={qc}>
        <WarmupHarness slowThresholdMs={200} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByTestId('warmup-phase'))
      .toHaveTextContent('idle')
    await expect
      .element(screen.getByText(/Waking up backend service/i))
      .not.toBeInTheDocument()
  })

  it('shows waking status during slow cold start and transitions to ready when backend responds', async () => {
    let resolveConfig!: (cfg: PublicConfig) => void
    vi.spyOn(publicApi, 'getPublicConfig').mockImplementation(
      () =>
        new Promise<PublicConfig>((resolve) => {
          resolveConfig = resolve
        })
    )
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const screen = await render(
      <QueryClientProvider client={qc}>
        <WarmupHarness slowThresholdMs={30} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByTestId('warmup-phase'))
      .toHaveTextContent('waking')
    await expect
      .element(screen.getByText(/Waking up backend service/i))
      .toBeInTheDocument()

    resolveConfig(demoPublicConfig)

    await expect
      .element(screen.getByTestId('warmup-phase'))
      .toHaveTextContent('ready')
    await expect
      .element(screen.getByText(/Backend service is ready/i))
      .toBeInTheDocument()
  })

  it('shows error banner with retry button on failure and recovers to ready on retry', async () => {
    const spy = vi
      .spyOn(publicApi, 'getPublicConfig')
      .mockRejectedValueOnce(new Error('network error'))
      .mockResolvedValueOnce(demoPublicConfig)

    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const screen = await render(
      <QueryClientProvider client={qc}>
        <WarmupHarness slowThresholdMs={50} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByTestId('warmup-phase'))
      .toHaveTextContent('error')
    await expect
      .element(screen.getByText(/Unable to reach the backend service/i))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))

    await expect
      .element(screen.getByTestId('warmup-phase'))
      .toHaveTextContent('ready')
    expect(spy).toHaveBeenCalledTimes(2)
  })

  it('shows demo credentials card when demoMode is true and fills inputs on one-click Fill', async () => {
    vi.spyOn(publicApi, 'getPublicConfig').mockResolvedValue(demoPublicConfig)
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const router = createAuthFormRouter(qc)

    const screen = await render(
      <QueryClientProvider client={qc}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Demo Account (Read-Only)'))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Fill' }))

    await expect.element(screen.getByLabelText('Username')).toHaveValue('admin')
    await expect
      .element(screen.getByLabelText('Password'))
      .toHaveValue('admin123')
  })

  it('hides demo credentials card when demoMode is false', async () => {
    vi.spyOn(publicApi, 'getPublicConfig').mockResolvedValue({
      ...demoPublicConfig,
      demoMode: false,
    })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const router = createAuthFormRouter(qc)

    const screen = await render(
      <QueryClientProvider client={qc}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByRole('button', { name: 'Sign In' }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Demo Account (Read-Only)'))
      .not.toBeInTheDocument()
  })
})
