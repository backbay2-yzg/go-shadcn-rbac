import { useEffect, useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { authApi, publicApi } from '@/api'
import {
  Building2,
  Loader2,
  LogIn,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ApiError, ErrorCode } from '@/api/client'
import type { TokenPair } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { establishSession, sanitizeRedirect } from '@/lib/session'
import { tokenStorage } from '@/lib/token'
import { cn } from '@/lib/utils'
import { hasFeature, usePublicConfig } from '@/hooks/use-public-config'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { PasswordInput } from '@/components/password-input'
import { useDebouncedValue } from '../../use-debounced-value'
import { useResolvedTenant } from '../../use-resolved-tenant'
import { getDemoCredentials, isEnvDemoMode } from '../demo-config'

interface FormValues {
  tenantCode?: string
  username: string
  password: string
  captchaCode?: string
}

interface UserAuthFormProps extends React.HTMLAttributes<HTMLFormElement> {
  redirectTo?: string
  tenantCode?: string
  demoMode?: boolean
  onTenantCodeChange?: (tenantCode: string) => void
}

/**
 * 登录表单。多租户开启时：
 * - 按当前域名（子域名）识别租户，识别成功则隐藏租户编码输入框
 * - 否则显示租户编码输入框（留空 = 平台租户），并记住上次输入
 */
export function UserAuthForm({
  className,
  redirectTo,
  tenantCode,
  demoMode,
  onTenantCodeChange,
  ...props
}: UserAuthFormProps) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [isLoading, setIsLoading] = useState(false)
  const [captchaRequired, setCaptchaRequired] = useState(false)
  const [mfaToken, setMfaToken] = useState('')
  const [mfaCode, setMfaCode] = useState('')
  const navigate = useNavigate()

  const formSchema = useMemo(
    () =>
      z.object({
        tenantCode: z.string().optional(),
        username: z.string().min(1, t('validation.requiredUsername')),
        password: z.string().min(1, t('validation.requiredPassword')),
        captchaCode: z.string().optional(),
      }),
    [t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: {
      tenantCode: tokenStorage.getLastTenant(),
      username: '',
      password: '',
      captchaCode: '',
    },
  })

  const watchedTenantCode = useWatch({
    control: form.control,
    name: 'tenantCode',
  })
  const localDebouncedTenantCode = useDebouncedValue(
    (watchedTenantCode ?? '').trim()
  )
  const effectiveTenantCode =
    tenantCode !== undefined ? tenantCode : localDebouncedTenantCode

  const { data: publicConfig } = usePublicConfig(effectiveTenantCode, {
    silent: true,
  })
  const showDemoCard = Boolean(
    demoMode ?? (publicConfig?.demoMode || isEnvDemoMode())
  )
  const demoCreds = useMemo(() => getDemoCredentials(), [])
  const tenantEnabled = hasFeature(publicConfig, 'tenant')
  const { bySubdomain, subdomainCode, subdomainName } =
    useResolvedTenant(tenantEnabled)
  const showCaptcha =
    captchaRequired ||
    publicConfig?.params?.['security.captcha.mode'] === 'always'

  const {
    data: captcha,
    isFetching: loadingCaptcha,
    refetch: refetchCaptcha,
  } = useQuery({
    queryKey: ['login-captcha'],
    queryFn: () => publicApi.getCaptcha(),
    enabled: showCaptcha,
    staleTime: 0,
    refetchOnWindowFocus: false,
  })

  function fillDemoAccount() {
    if (tenantEnabled && !bySubdomain) {
      form.setValue('tenantCode', demoCreds.tenantCode, {
        shouldValidate: true,
      })
    }
    form.setValue('username', demoCreds.username, { shouldValidate: true })
    form.setValue('password', demoCreds.password, { shouldValidate: true })
    form.clearErrors()
  }

  async function refreshCaptcha() {
    form.setValue('captchaCode', '')
    await refetchCaptcha()
  }

  useEffect(() => {
    if (bySubdomain && subdomainCode) {
      form.setValue('tenantCode', subdomainCode)
      onTenantCodeChange?.(subdomainCode)
      return
    }
    onTenantCodeChange?.(tenantEnabled ? (watchedTenantCode ?? '').trim() : '')
  }, [
    bySubdomain,
    subdomainCode,
    tenantEnabled,
    watchedTenantCode,
    form,
    onTenantCodeChange,
  ])

  async function finishSignIn(tokens: TokenPair) {
    const me = await establishSession(tokens, qc)
    toast.success(
      t('auth.welcomeBack', { name: me?.user.nickname || me?.user.username })
    )
    const safeRedirect = sanitizeRedirect(redirectTo) ?? '/'
    const restricted = Boolean(
      tokens.mustChangePwd ||
      tokens.mfaSetupRequired ||
      me?.user.mustChangePwd ||
      me?.user.mfaSetupRequired
    )
    const target = restricted ? '/profile' : safeRedirect
    await navigate({ href: target, replace: true })
  }

  async function onSubmit(data: FormValues) {
    if (showCaptcha && !data.captchaCode?.trim()) {
      form.setError('captchaCode', { message: t('validation.requiredCaptcha') })
      return
    }
    setIsLoading(true)
    try {
      const targetTenantCode = tenantEnabled
        ? (data.tenantCode ?? '').trim()
        : ''
      const tokens = await authApi.login({
        tenantCode: targetTenantCode,
        username: data.username,
        password: data.password,
        captchaId: showCaptcha ? (captcha?.captchaId ?? '') : undefined,
        captchaCode: showCaptcha ? (data.captchaCode ?? '').trim() : undefined,
      })
      if (tenantEnabled && !bySubdomain) {
        tokenStorage.setLastTenant(targetTenantCode)
      }
      if (tokens.mfaRequired && tokens.mfaToken) {
        setMfaToken(tokens.mfaToken)
        setMfaCode('')
        return
      }
      await finishSignIn(tokens)
    } catch (e) {
      if (e instanceof ApiError && e.code === ErrorCode.InvalidCaptcha) {
        form.setValue('captchaCode', '')
        if (showCaptcha) {
          await refreshCaptcha()
        } else {
          setCaptchaRequired(true)
        }
      } else if (showCaptcha) {
        await refreshCaptcha()
      }
      handleServerError(e, form)
    } finally {
      setIsLoading(false)
    }
  }

  async function onSubmitMFA(e: React.FormEvent) {
    e.preventDefault()
    if (!mfaCode.trim()) return
    setIsLoading(true)
    try {
      const tokens = await authApi.verifyMFALogin({
        mfaToken,
        code: mfaCode.trim(),
      })
      await finishSignIn(tokens)
    } catch (err) {
      handleServerError(err)
    } finally {
      setIsLoading(false)
    }
  }

  if (mfaToken) {
    return (
      <form
        onSubmit={(e) => void onSubmitMFA(e)}
        className={cn('grid gap-3', className)}
      >
        <div className='space-y-1'>
          <div className='flex items-center gap-2 text-sm font-medium'>
            <ShieldCheck className='size-4 text-primary' />
            {t('mfa.challengeTitle')}
          </div>
          <p className='text-xs text-muted-foreground'>
            {t('mfa.challengeDesc')}
          </p>
        </div>
        <Input
          autoFocus
          className='font-mono'
          placeholder={t('mfa.codePlaceholder')}
          value={mfaCode}
          onChange={(e) => setMfaCode(e.target.value)}
        />
        <Button type='submit' disabled={isLoading || mfaCode.trim().length < 6}>
          {isLoading ? <Loader2 className='animate-spin' /> : <ShieldCheck />}
          {t('mfa.verifySubmit')}
        </Button>
        <Button
          type='button'
          variant='ghost'
          size='sm'
          onClick={() => {
            setMfaToken('')
            setMfaCode('')
          }}
        >
          {t('mfa.backToPassword')}
        </Button>
      </form>
    )
  }

  return (
    <Form {...form}>
      <form
        onSubmit={form.handleSubmit(onSubmit)}
        className={cn('grid gap-3', className)}
        {...props}
      >
        {tenantEnabled && bySubdomain && (
          <div className='flex items-center gap-2 rounded-md border bg-muted/40 px-3 py-2 text-sm'>
            <Building2 className='size-4 text-muted-foreground' />
            <span>{subdomainName}</span>
          </div>
        )}
        {tenantEnabled && !bySubdomain && (
          <FormField
            control={form.control}
            name='tenantCode'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('auth.tenantCode')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder={t('auth.tenantCodePlaceholder')}
                    autoComplete='organization'
                    {...field}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        )}
        <FormField
          control={form.control}
          name='username'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('auth.username')}</FormLabel>
              <FormControl>
                <Input
                  placeholder={t('auth.usernamePlaceholder')}
                  autoComplete='username'
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={form.control}
          name='password'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('auth.password')}</FormLabel>
              <FormControl>
                <PasswordInput
                  placeholder={t('auth.passwordPlaceholder')}
                  autoComplete='current-password'
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        {showCaptcha && (
          <FormField
            control={form.control}
            name='captchaCode'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('auth.captcha')}</FormLabel>
                <div className='flex items-center gap-2'>
                  <FormControl>
                    <Input
                      placeholder={t('auth.captchaPlaceholder')}
                      autoComplete='off'
                      {...field}
                    />
                  </FormControl>
                  <button
                    type='button'
                    onClick={() => void refreshCaptcha()}
                    disabled={loadingCaptcha}
                    title={t('auth.captchaRefresh')}
                    className='flex h-9 w-[120px] shrink-0 items-center justify-center overflow-hidden rounded-md border bg-muted/40 transition hover:opacity-90'
                  >
                    {captcha?.imageData ? (
                      <img
                        src={captcha.imageData}
                        alt={t('auth.captcha')}
                        className='h-full w-full object-contain'
                      />
                    ) : (
                      <RefreshCw
                        className={cn(
                          'size-4 text-muted-foreground',
                          loadingCaptcha && 'animate-spin'
                        )}
                      />
                    )}
                  </button>
                </div>
                <FormMessage />
              </FormItem>
            )}
          />
        )}
        <Button className='mt-2' disabled={isLoading}>
          {isLoading ? <Loader2 className='animate-spin' /> : <LogIn />}
          {t('auth.signInButton')}
        </Button>
        {showDemoCard && (
          <div className='mt-1 space-y-2 rounded-md border bg-muted/40 p-3 text-xs'>
            <div className='flex items-center justify-between gap-2'>
              <span className='flex items-center gap-1.5 font-medium text-foreground'>
                <ShieldAlert className='size-3.5 text-sky-600 dark:text-sky-400' />
                {t('auth.demoAccountTitle')}
              </span>
              <Button
                type='button'
                size='sm'
                variant='secondary'
                className='h-6 px-2 text-xs'
                onClick={fillDemoAccount}
              >
                {t('auth.demoFillButton')}
              </Button>
            </div>
            <div className='flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[11px] text-muted-foreground'>
              <span>
                {t('auth.username')}:{' '}
                <strong className='text-foreground'>
                  {demoCreds.username}
                </strong>
              </span>
              <span>
                {t('auth.password')}:{' '}
                <strong className='text-foreground'>
                  {demoCreds.password}
                </strong>
              </span>
              {tenantEnabled && !bySubdomain && demoCreds.tenantCode && (
                <span>
                  {t('auth.tenantCode')}:{' '}
                  <strong className='text-foreground'>
                    {demoCreds.tenantCode}
                  </strong>
                </span>
              )}
            </div>
            <p className='text-[11px] leading-relaxed text-muted-foreground'>
              {t('auth.demoAccountDesc')}
            </p>
          </div>
        )}
      </form>
    </Form>
  )
}
