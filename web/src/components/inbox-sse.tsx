import { useEffect, useRef } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { messageApi } from '@/api'
import { Mail } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { API_BASE_URL, refreshAccessTokenSingleFlight } from '@/api/client'
import { useAuthStore } from '@/stores/auth-store'
import { clearSessionState } from '@/lib/session'
import { tokenStorage } from '@/lib/token'
import { usePermission } from '@/hooks/use-permission'
import { useFeature } from '@/hooks/use-public-config'
import { Button } from '@/components/ui/button'

interface SSEPayload {
  type?: string
  payload?: {
    title?: string
  }
}

const INITIAL_RETRY_MS = 2_000
const MAX_RETRY_MS = 30_000

/**
 * 常驻 SSE 事件流连接（置于 AuthenticatedLayout 锁屏分支之上，锁屏/解锁不中断连接，锁屏态仍可实时接收 kick 下线事件）。
 * 在强制改密（mustChangePwd）或强制 MFA（mfaSetupRequired）受限态下暂停连接，避免触发 40303/40304 重连风暴。
 */
export function InboxSSEStream() {
  const enabled = useFeature('message')
  const can = usePermission()
  const canViewInbox = can('message:inbox:list')
  const { t } = useTranslation()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const userId = useAuthStore((s) => s.me?.user.id ?? '')
  const tenantId = useAuthStore((s) => s.me?.tenant.id ?? '')
  const restricted = useAuthStore((s) =>
    Boolean(s.me?.user.mustChangePwd || s.me?.user.mfaSetupRequired)
  )

  const tRef = useRef(t)
  const navigateRef = useRef(navigate)
  const canViewInboxRef = useRef(canViewInbox)
  useEffect(() => {
    tRef.current = t
    navigateRef.current = navigate
    canViewInboxRef.current = canViewInbox
  })

  useEffect(() => {
    if (!enabled || !userId || restricted) return
    const controller = new AbortController()
    let reconnectTimer: ReturnType<typeof setTimeout> | null = null
    let disposed = false
    let retryDelay = INITIAL_RETRY_MS

    const handleEvent = (ev: SSEPayload) => {
      if (ev.type === 'message') {
        if (!canViewInboxRef.current) return
        void qc.invalidateQueries({ queryKey: ['messages'] })
        void qc.invalidateQueries({ queryKey: ['inbox-unread'] })
        if (ev.payload?.title) {
          toast.info(
            tRef.current('messages.sseNewMessage', { title: ev.payload.title })
          )
        }
      } else if (ev.type === 'notice') {
        void qc.invalidateQueries({ queryKey: ['published-notices'] })
        if (ev.payload?.title) {
          toast.info(
            tRef.current('messages.sseNewNotice', { title: ev.payload.title })
          )
        }
      } else if (ev.type === 'kick') {
        toast.error(tRef.current('messages.sseKicked'))
        clearSessionState(qc)
        void navigateRef.current({ to: '/sign-in', replace: true })
      }
    }

    const connect = async (refreshedOnce = false): Promise<void> => {
      const token = tokenStorage.getAccess()
      if (!token || disposed) return
      try {
        const res = await fetch(`${API_BASE_URL}/message/stream`, {
          headers: {
            Authorization: `Bearer ${token}`,
            Accept: 'text/event-stream',
          },
          signal: controller.signal,
        })
        if (res.status === 401) {
          if (!refreshedOnce) {
            try {
              await refreshAccessTokenSingleFlight()
              if (!disposed) {
                void connect(true)
              }
              return
            } catch {
              if (!disposed && tokenStorage.getAccess() === token) {
                clearSessionState(qc)
                void navigateRef.current({ to: '/sign-in', replace: true })
              }
              return
            }
          }
          if (!disposed && tokenStorage.getAccess() === token) {
            clearSessionState(qc)
            void navigateRef.current({ to: '/sign-in', replace: true })
          }
          return
        }
        if (res.status === 403 || res.status === 404) return
        if (!res.ok || !res.body) {
          throw new Error(`SSE HTTP ${res.status}`)
        }

        retryDelay = INITIAL_RETRY_MS
        const reader = res.body.getReader()
        const decoder = new TextDecoder()
        let buf = ''
        while (!disposed) {
          const { done, value } = await reader.read()
          if (done) break
          // 拼接后再归一化 CRLF，避免 \r 与 \n 被拆分到相邻 chunk 时粘包卡死
          buf = (buf + decoder.decode(value, { stream: true })).replace(
            /\r\n/g,
            '\n'
          )
          const parts = buf.split('\n\n')
          buf = parts.pop() ?? ''
          for (const frame of parts) {
            const dataLines = frame
              .split('\n')
              .filter((l) => l.startsWith('data:'))
              .map((l) => l.slice(5).trimStart())
            if (dataLines.length === 0) continue
            try {
              const parsed = JSON.parse(dataLines.join('\n')) as SSEPayload
              handleEvent(parsed)
            } catch {
              // ignore heartbeat or non-JSON
            }
          }
        }
      } catch {
        // aborted or disconnected
      }
      if (!disposed) {
        const delay = retryDelay
        retryDelay = Math.min(retryDelay * 2, MAX_RETRY_MS)
        reconnectTimer = setTimeout(() => {
          void connect(false)
        }, delay)
      }
    }

    void connect(false)

    return () => {
      disposed = true
      controller.abort()
      if (reconnectTimer) clearTimeout(reconnectTimer)
    }
  }, [enabled, userId, tenantId, restricted, qc])

  return null
}

/** 顶栏站内信未读角标入口按钮（严格按 message:inbox:list 权限与非受限态门控） */
export function InboxUnreadButton() {
  const enabled = useFeature('message')
  const can = usePermission()
  const canViewInbox = can('message:inbox:list')
  const { t } = useTranslation()
  const navigate = useNavigate()
  const userId = useAuthStore((s) => s.me?.user.id ?? '')
  const tenantId = useAuthStore((s) => s.me?.tenant.id ?? '')
  const restricted = useAuthStore((s) =>
    Boolean(s.me?.user.mustChangePwd || s.me?.user.mfaSetupRequired)
  )

  const { data } = useQuery({
    queryKey: ['inbox-unread', tenantId, userId],
    queryFn: messageApi.getUnreadMessageCount,
    enabled: enabled && Boolean(userId) && canViewInbox && !restricted,
    staleTime: 30_000,
  })

  if (!enabled || !canViewInbox || restricted) return null

  const unread = data?.unreadCount ?? 0

  return (
    <Button
      variant='ghost'
      size='icon'
      className='relative rounded-full'
      title={t('messages.title')}
      aria-label={t('messages.title')}
      onClick={() => void navigate({ to: '/message/inbox' })}
    >
      <Mail className='size-4' />
      {unread > 0 && (
        <span className='absolute -end-0.5 -top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-primary px-1 text-[10px] font-medium text-primary-foreground'>
          {unread > 99 ? '99+' : unread}
        </span>
      )}
    </Button>
  )
}
