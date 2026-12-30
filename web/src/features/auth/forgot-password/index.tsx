import { useEffect, useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { authApi } from '@/api'
import { Building2, KeyRound, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { handleServerError } from '@/lib/handle-server-error'
import { tokenStorage } from '@/lib/token'
import { hasFeature, usePublicConfig } from '@/hooks/use-public-config'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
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
import { AuthLayout } from '../auth-layout'
import { useDebouncedValue } from '../use-debounced-value'
import { useResolvedTenant } from '../use-resolved-tenant'
import { useVerifyCodeCooldown } from '../use-verify-code-cooldown'

interface FormValues {
  tenantCode: string
  target: string
  verifyCode: string
  newPassword: string
}

export function ForgotPassword() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { tenant: searchTenant } = useSearch({
    from: '/(auth)/forgot-password',
  })
  const [sending, setSending] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const { cooldown, start: startCooldown } = useVerifyCodeCooldown(60)

  const schema = useMemo(
    () =>
      z.object({
        tenantCode: z.string(),
        target: z.string().min(3, t('validation.requiredName')).max(191),
        verifyCode: z.string().min(4, t('validation.requiredCaptcha')).max(12),
        newPassword: z
          .string()
          .min(6, t('validation.requiredPassword'))
          .max(64),
      }),
    [t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      tenantCode: searchTenant ?? tokenStorage.getLastTenant(),
      target: '',
      verifyCode: '',
      newPassword: '',
    },
  })

  const watchedTenantCode = useWatch({
    control: form.control,
    name: 'tenantCode',
  })
  const debouncedTenantCode = useDebouncedValue(
    (watchedTenantCode ?? '').trim()
  )
  const { data: publicConfig, isLoading: configLoading } =
    usePublicConfig(debouncedTenantCode)
  const tenantEnabled = hasFeature(publicConfig, 'tenant')
  const notifyEnabled = hasFeature(publicConfig, 'notify')
  const { bySubdomain, subdomainCode, subdomainName } =
    useResolvedTenant(tenantEnabled)

  useEffect(() => {
    if (bySubdomain && subdomainCode) {
      form.setValue('tenantCode', subdomainCode)
    }
  }, [bySubdomain, subdomainCode, form])

  const sendCode = async () => {
    const valid = await form.trigger('target')
    if (!valid) return
    const target = form.getValues('target').trim()
    const channel = target.includes('@') ? 'email' : 'sms'
    setSending(true)
    try {
      await authApi.sendVerifyCode({
        tenantCode: tenantEnabled ? form.getValues('tenantCode').trim() : '',
        purpose: 'reset_password',
        channel,
        target,
      })
      toast.success(t('selfAuth.codeSent'))
      startCooldown(60)
    } catch (e) {
      handleServerError(e, form)
    } finally {
      setSending(false)
    }
  }

  const onSubmit = async (v: FormValues) => {
    setSubmitting(true)
    try {
      await authApi.resetPassword({
        tenantCode: tenantEnabled ? v.tenantCode.trim() : '',
        target: v.target.trim(),
        verifyCode: v.verifyCode.trim(),
        newPassword: v.newPassword,
      })
      toast.success(t('selfAuth.resetSuccess'))
      void navigate({ to: '/sign-in', replace: true })
    } catch (e) {
      handleServerError(e, form)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <AuthLayout tenantCode={debouncedTenantCode}>
      <Card className='w-full max-w-sm gap-4'>
        <CardHeader>
          <CardTitle className='text-lg tracking-tight'>
            {t('selfAuth.forgotTitle')}
          </CardTitle>
          <CardDescription>{t('selfAuth.forgotDesc')}</CardDescription>
        </CardHeader>
        <CardContent>
          {configLoading && !publicConfig ? (
            <div className='flex justify-center py-8'>
              <Loader2 className='size-5 animate-spin text-muted-foreground' />
            </div>
          ) : !notifyEnabled ? (
            <div className='space-y-4 text-sm text-muted-foreground'>
              <p>{t('selfAuth.forgotDisabled')}</p>
              <Button asChild variant='outline' className='w-full'>
                <Link to='/sign-in'>{t('selfAuth.backToSignIn')}</Link>
              </Button>
            </div>
          ) : (
            <Form {...form}>
              <form
                onSubmit={form.handleSubmit(onSubmit)}
                className='grid gap-3'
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
                        <FormLabel>{t('selfAuth.tenantCode')}</FormLabel>
                        <FormControl>
                          <Input {...field} />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                )}
                <FormField
                  control={form.control}
                  name='target'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('selfAuth.emailOrPhone')}</FormLabel>
                      <FormControl>
                        <Input {...field} placeholder='you@example.com' />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name='verifyCode'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('selfAuth.verifyCode')}</FormLabel>
                      <div className='flex gap-2'>
                        <FormControl>
                          <Input
                            {...field}
                            placeholder={t('selfAuth.verifyCodePlaceholder')}
                          />
                        </FormControl>
                        <Button
                          type='button'
                          variant='outline'
                          disabled={sending || cooldown > 0}
                          onClick={() => void sendCode()}
                        >
                          {cooldown > 0
                            ? `${cooldown}s`
                            : t('selfAuth.sendCode')}
                        </Button>
                      </div>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name='newPassword'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('selfAuth.newPassword')}</FormLabel>
                      <FormControl>
                        <PasswordInput {...field} />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <Button
                  type='submit'
                  className='mt-2 w-full'
                  disabled={submitting}
                >
                  {submitting ? (
                    <Loader2 className='size-4 animate-spin' />
                  ) : (
                    <KeyRound className='size-4' />
                  )}
                  {t('selfAuth.resetSubmit')}
                </Button>
                <div className='text-center text-xs text-muted-foreground'>
                  <Link
                    to='/sign-in'
                    className='underline hover:text-foreground'
                  >
                    {t('selfAuth.backToSignIn')}
                  </Link>
                </div>
              </form>
            </Form>
          )}
        </CardContent>
      </Card>
    </AuthLayout>
  )
}
