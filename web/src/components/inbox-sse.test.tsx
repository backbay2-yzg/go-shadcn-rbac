import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { CurrentUser } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { tokenStorage } from '@/lib/token'
import { InboxSSEStream, InboxUnreadButton } from './inbox-sse'

const mocks = vi.hoisted(() => ({
  navigate: vi.fn(),
  getUnreadMessageCount: vi.fn(),
  toastInfo: vi.fn(),
  toastError: vi.fn(),
}))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => mocks.navigate,
  }
})

vi.mock('@/hooks/use-public-config', () => ({
  useFeature: (name: string) => name === 'message',
}))

vi.mock('@/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api')>()
  return {
    ...actual,
    messageApi: {
      ...actual.messageApi,
      getUnreadMessageCount: mocks.getUnreadMessageCount,
    },
  }
})

vi.mock('sonner', () => ({
  toast: {
    info: mocks.toastInfo,
    error: mocks.toastError,
    success: vi.fn(),
  },
}))

function makeMe(
  permissions: string[],
  overrides?: Partial<CurrentUser['user']>
): CurrentUser {
  return {
    user: {
      id: '101',
      username: 'alice',
      nickname: 'Alice',
      email: 'alice@example.com',
      phone: '',
      avatar: '',
      gender: 0,
      locale: 'en-US',
      timezone: 'UTC',
      mustChangePwd: false,
      mfaSetupRequired: false,
      deptId: '0',
      deptName: '',
      ...overrides,
    },
    tenant: { id: '1', code: 'platform', name: 'Platform', isPlatform: true },
    roles: ['viewer'],
    permissions,
    isSuperAdmin: false,
  }
}

function createSseStreamResponse() {
  const encoder = new TextEncoder()
  let controllerRef: ReadableStreamDefaultController<Uint8Array> | null = null
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      controllerRef = controller
    },
  })
  return {
    response: new Response(stream, {
      status: 200,
      headers: { 'Content-Type': 'text/event-stream' },
    }),
    push(frame: string) {
      controllerRef?.enqueue(encoder.encode(frame))
    },
    close() {
      controllerRef?.close()
    },
  }
}

describe('InboxSSEStream & InboxUnreadButton', () => {
  const originalFetch = window.fetch

  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    tokenStorage.set('access-token-1', 'refresh-token-1')
    mocks.getUnreadMessageCount.mockResolvedValue({ unreadCount: 3 })
  })

  afterEach(() => {
    window.fetch = originalFetch
    tokenStorage.clear()
    useAuthStore.setState({
      me: null,
      menus: [],
      menuByPath: {},
      loaded: false,
    })
  })

  it('skips unread-count query and renders null without message:inbox:list while keeping SSE notice/kick active', async () => {
    const sse = createSseStreamResponse()
    const fetchSpy = vi.fn().mockResolvedValue(sse.response)
    window.fetch = fetchSpy as unknown as typeof fetch

    useAuthStore.setState({
      me: makeMe([]),
      menus: [],
      menuByPath: {},
      loaded: true,
    })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const invalidateSpy = vi.spyOn(qc, 'invalidateQueries')

    const screen = await render(
      <QueryClientProvider client={qc}>
        <InboxSSEStream />
        <InboxUnreadButton />
      </QueryClientProvider>
    )

    expect(screen.container.innerHTML).toBe('')
    expect(mocks.getUnreadMessageCount).not.toHaveBeenCalled()

    await vi.waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(1))

    sse.push('data: {"type":"message","payload":{"title":"Private DM"}}\n\n')
    sse.push('data: {"type":"notice","payload":{"title":"Maintenance"}}\n\n')

    await vi.waitFor(() =>
      expect(mocks.toastInfo).toHaveBeenCalledWith(
        'New notice published: Maintenance'
      )
    )
    expect(mocks.toastInfo).not.toHaveBeenCalledWith('New message: Private DM')
    expect(invalidateSpy).toHaveBeenCalledWith({
      queryKey: ['published-notices'],
    })
    expect(invalidateSpy).not.toHaveBeenCalledWith({ queryKey: ['messages'] })

    sse.push('data: {"type":"kick"}\n\n')
    await vi.waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({
        to: '/sign-in',
        replace: true,
      })
    )
    expect(useAuthStore.getState().me).toBeNull()
    sse.close()
  })

  it('normalizes CRLF split across chunk boundaries without stalling', async () => {
    const sse = createSseStreamResponse()
    window.fetch = vi
      .fn()
      .mockResolvedValue(sse.response) as unknown as typeof fetch

    useAuthStore.setState({
      me: makeMe(['message:inbox:list']),
      menus: [],
      menuByPath: {},
      loaded: true,
    })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    await render(
      <QueryClientProvider client={qc}>
        <InboxSSEStream />
      </QueryClientProvider>
    )

    sse.push('data: {"type":"notice","payload":{"title":"Split Frame"}}\r')
    sse.push('\n\r\n')

    await vi.waitFor(() =>
      expect(mocks.toastInfo).toHaveBeenCalledWith(
        'New notice published: Split Frame'
      )
    )
    sse.close()
  })

  it('stops retrying on HTTP 403 and pauses SSE + badge while mfaSetupRequired is true', async () => {
    const fetchSpy = vi
      .fn()
      .mockResolvedValue(new Response(null, { status: 403 }))
    window.fetch = fetchSpy as unknown as typeof fetch

    useAuthStore.setState({
      me: makeMe(['message:inbox:list'], { mfaSetupRequired: true }),
      menus: [],
      menuByPath: {},
      loaded: true,
    })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <InboxSSEStream />
        <InboxUnreadButton />
      </QueryClientProvider>
    )

    expect(screen.container.innerHTML).toBe('')
    expect(fetchSpy).not.toHaveBeenCalled()
    expect(mocks.getUnreadMessageCount).not.toHaveBeenCalled()
  })

  it('fetches unread count, renders badge, and navigates when message:inbox:list is granted', async () => {
    const sse = createSseStreamResponse()
    window.fetch = vi
      .fn()
      .mockResolvedValue(sse.response) as unknown as typeof fetch

    useAuthStore.setState({
      me: makeMe(['message:inbox:list']),
      menus: [],
      menuByPath: {},
      loaded: true,
    })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    const screen = await render(
      <QueryClientProvider client={qc}>
        <InboxSSEStream />
        <InboxUnreadButton />
      </QueryClientProvider>
    )

    const btn = screen.getByRole('button', { name: 'Inbox' })
    await expect.element(btn).toBeInTheDocument()
    await vi.waitFor(() =>
      expect(mocks.getUnreadMessageCount).toHaveBeenCalledTimes(1)
    )
    await expect.element(screen.getByText('3')).toBeInTheDocument()

    await userEvent.click(btn)
    expect(mocks.navigate).toHaveBeenCalledWith({ to: '/message/inbox' })
    sse.close()
  })
})
