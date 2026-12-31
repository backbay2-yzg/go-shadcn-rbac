import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { authApi } from '@/api'
import { Lock, LogOut, RotateCcw, Unlock } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ApiError, ErrorCode } from '@/api/client'
import { useAuthStore } from '@/stores/auth-store'
import { useUIPrefsStore } from '@/stores/ui-prefs-store'
import {
  clearSessionState,
  exitImpersonation,
  hasImpersonateReturnTokens,
} from '@/lib/session'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { PasswordInput } from '@/components/password-input'

export function LockScreenOverlay() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const locked = useUIPrefsStore((s) => s.locked)
  const setLocked = useUIPrefsStore((s) => s.setLocked)
  const me = useAuthStore((s) => s.me)
  const [password, setPassword] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [exiting, setExiting] = useState(false)
  const [error, setError] = useState('')

  if (!locked || !me) return null

  const hasReturnTokens = hasImpersonateReturnTokens()
  const isImpersonating = Boolean(me.impersonated || hasReturnTokens)

  const unlock = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!password) return
    setSubmitting(true)
    setError('')
    try {
      await authApi.verifyPassword({ password })
      setPassword('')
      setLocked(false)
      toast.success(t('nav.unlocked'))
    } catch (err) {
      if (err instanceof ApiError && err.code !== ErrorCode.BadCredentials) {
        setError(err.message)
      } else {
        setError(t('nav.unlockFailed'))
      }
    } finally {
      setSubmitting(false)
    }
  }

  const handleExitImpersonate = async () => {
    setExiting(true)
    try {
      const ok = await exitImpersonation(qc)
      if (ok) {
        toast.success(t('tenant.tenants.impersonateExited'))
        void navigate({ to: '/tenant/tenants', replace: true })
      } else {
        toast.error(t('auth.sessionExpired'))
        void navigate({ to: '/sign-in', replace: true })
      }
    } finally {
      setExiting(false)
    }
  }

  const signOut = async () => {
    try {
      await authApi.logout()
    } catch {
      // 会话可能已失效，忽略
    }
    clearSessionState(qc)
    void navigate({ to: '/sign-in', replace: true })
  }

  const initials = (me.user.nickname || me.user.username)
    .slice(0, 2)
    .toUpperCase()

  return (
    <div className='fixed inset-0 z-50 flex items-center justify-center bg-background/85 p-4 backdrop-blur-md'>
      <Card className='w-full max-w-sm'>
        <CardHeader className='items-center text-center'>
          <Avatar className='size-14'>
            <AvatarImage src={me.user.avatar || undefined} />
            <AvatarFallback>{initials}</AvatarFallback>
          </Avatar>
          <CardTitle className='mt-2 flex items-center justify-center gap-1.5 text-lg'>
            <Lock className='size-4' />
            {me.user.nickname || me.user.username}
          </CardTitle>
          <CardDescription>
            {isImpersonating
              ? t('nav.lockScreenImpersonatingHint')
              : t('nav.lockScreenDesc')}
          </CardDescription>
        </CardHeader>
        <CardContent className='space-y-3'>
          {isImpersonating ? (
            <div className='space-y-3'>
              {hasReturnTokens && (
                <Button
                  type='button'
                  className='w-full'
                  disabled={exiting}
                  onClick={() => void handleExitImpersonate()}
                >
                  <RotateCcw className='size-4' />
                  {t('tenant.tenants.exitImpersonate')}
                </Button>
              )}
              <Button
                type='button'
                variant={hasReturnTokens ? 'ghost' : 'default'}
                className='w-full'
                onClick={() => void signOut()}
              >
                <LogOut className='size-4' />
                {t('nav.signOut')}
              </Button>
            </div>
          ) : (
            <form onSubmit={(e) => void unlock(e)} className='space-y-3'>
              <PasswordInput
                autoFocus
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={t('auth.passwordPlaceholder')}
              />
              {error && <p className='text-xs text-destructive'>{error}</p>}
              <Button
                type='submit'
                className='w-full'
                disabled={submitting || !password}
              >
                <Unlock className='size-4' />
                {t('nav.unlockScreen')}
              </Button>
              <p className='text-center text-xs text-muted-foreground'>
                {t('nav.lockScreenOAuthHint')}
              </p>
              <Button
                type='button'
                variant='ghost'
                className='w-full'
                onClick={() => void signOut()}
              >
                <LogOut className='size-4' />
                {t('nav.signOut')}
              </Button>
            </form>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
