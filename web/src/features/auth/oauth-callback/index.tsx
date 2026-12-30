import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { authApi, socialApi } from '@/api'
import { Loader2, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { TokenPair } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import {
  establishSession,
  OAUTH_MODE_STORAGE_KEY,
  OAUTH_PROVIDER_STORAGE_KEY,
  OAUTH_REDIRECT_STORAGE_KEY,
  sanitizeRedirect,
} from '@/lib/session'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { AuthLayout } from '../auth-layout'

export function OAuthCallback() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [errorState, setErrorState] = useState<{
    message: string
    isBind: boolean
  } | null>(null)
  const [mfaToken, setMfaToken] = useState('')
  const [mfaCode, setMfaCode] = useState('')
  const [verifyingMfa, setVerifyingMfa] = useState(false)
  const savedRedirectRef = useRef<string | null>(null)
  const ranRef = useRef(false)

  const completeSignIn = async (tokens: TokenPair) => {
    const me = await establishSession(tokens, qc)
    toast.success(t('social.loginSuccess'))
    const safeRedirect = sanitizeRedirect(savedRedirectRef.current) ?? '/'
    const restricted = Boolean(
      tokens.mustChangePwd ||
      tokens.mfaSetupRequired ||
      me?.user.mustChangePwd ||
      me?.user.mfaSetupRequired
    )
    const target = restricted ? '/profile' : safeRedirect
    void navigate({ href: target, replace: true })
  }

  useEffect(() => {
    if (ranRef.current) return
    ranRef.current = true
    const params = new URLSearchParams(window.location.search)
    const code = params.get('code') ?? ''
    const state = params.get('state') ?? ''
    const provider =
      params.get('provider') ||
      sessionStorage.getItem(OAUTH_PROVIDER_STORAGE_KEY) ||
      ''
    const mode = sessionStorage.getItem(OAUTH_MODE_STORAGE_KEY) || 'login'
    const isBind = mode === 'bind'
    // 先缓存回跳地址到 ref，再清理 storage，确保 MFA 二步验证完成后仍能跳回原页面
    savedRedirectRef.current = sessionStorage.getItem(
      OAUTH_REDIRECT_STORAGE_KEY
    )
    sessionStorage.removeItem(OAUTH_PROVIDER_STORAGE_KEY)
    sessionStorage.removeItem(OAUTH_MODE_STORAGE_KEY)
    sessionStorage.removeItem(OAUTH_REDIRECT_STORAGE_KEY)

    const run = async () => {
      if (!code || !state || !provider) {
        setErrorState({ message: t('social.callbackMissingParams'), isBind })
        return
      }
      try {
        if (isBind) {
          await socialApi.bindMySocial(provider, { code, state })
          toast.success(t('social.bindSuccess'))
          void navigate({ to: '/profile', replace: true })
          return
        }
        const tokens = await socialApi.oauthCallback(provider, { code, state })
        if (tokens.mfaRequired && tokens.mfaToken) {
          setMfaToken(tokens.mfaToken)
          setMfaCode('')
          return
        }
        await completeSignIn(tokens)
      } catch (e) {
        setErrorState({
          message: e instanceof Error ? e.message : t('social.callbackFailed'),
          isBind,
        })
      }
    }
    void run()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [navigate, qc, t])

  const submitMfa = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!mfaToken || mfaCode.trim().length < 6) return
    setVerifyingMfa(true)
    try {
      const tokens = await authApi.verifyMFALogin({
        mfaToken,
        code: mfaCode.trim(),
      })
      await completeSignIn(tokens)
    } catch (err) {
      handleServerError(err)
    } finally {
      setVerifyingMfa(false)
    }
  }

  return (
    <AuthLayout>
      <Card className='w-full max-w-sm'>
        <CardHeader>
          <CardTitle className='text-lg'>
            {mfaToken ? t('mfa.challengeTitle') : t('social.callbackTitle')}
          </CardTitle>
          <CardDescription>
            {mfaToken
              ? t('mfa.challengeDesc')
              : errorState
                ? t('social.callbackFailed')
                : t('social.callbackProcessing')}
          </CardDescription>
        </CardHeader>
        <CardContent className='flex flex-col items-center gap-4 py-4'>
          {mfaToken ? (
            <form
              onSubmit={(e) => void submitMfa(e)}
              className='grid w-full gap-3'
            >
              <Input
                autoFocus
                className='font-mono'
                placeholder={t('mfa.codePlaceholder')}
                value={mfaCode}
                onChange={(e) => setMfaCode(e.target.value)}
              />
              <Button
                type='submit'
                className='w-full'
                disabled={verifyingMfa || mfaCode.trim().length < 6}
              >
                {verifyingMfa ? (
                  <Loader2 className='size-4 animate-spin' />
                ) : (
                  <ShieldCheck className='size-4' />
                )}
                {t('mfa.verifySubmit')}
              </Button>
              <Button asChild type='button' variant='ghost' size='sm'>
                <Link to='/sign-in'>{t('selfAuth.backToSignIn')}</Link>
              </Button>
            </form>
          ) : errorState ? (
            <>
              <p className='text-center text-sm text-destructive'>
                {errorState.message}
              </p>
              <Button asChild variant='outline' className='w-full'>
                <Link to={errorState.isBind ? '/profile' : '/sign-in'}>
                  {errorState.isBind
                    ? t('social.backToProfile')
                    : t('selfAuth.backToSignIn')}
                </Link>
              </Button>
            </>
          ) : (
            <Loader2 className='size-6 animate-spin text-muted-foreground' />
          )}
        </CardContent>
      </Card>
    </AuthLayout>
  )
}
