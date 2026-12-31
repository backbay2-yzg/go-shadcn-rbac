import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link, useSearch } from '@tanstack/react-router'
import { socialApi } from '@/api'
import { Globe } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { handleServerError } from '@/lib/handle-server-error'
import { startOAuthFlow } from '@/lib/session'
import { tokenStorage } from '@/lib/token'
import { hasFeature, usePublicConfig } from '@/hooks/use-public-config'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { AuthLayout } from '../auth-layout'
import { useDebouncedValue } from '../use-debounced-value'
import { UserAuthForm } from './components/user-auth-form'
import { WarmupStatusBanner } from './components/warmup-status-banner'
import { isEnvDemoMode } from './demo-config'
import { useBackendWarmup } from './use-backend-warmup'

export function SignIn() {
  const { t } = useTranslation()
  const { redirect } = useSearch({ from: '/(auth)/sign-in' })
  const [activeTenantCode, setActiveTenantCode] = useState(() =>
    tokenStorage.getLastTenant()
  )
  const debouncedTenantCode = useDebouncedValue(activeTenantCode.trim())
  const {
    data: publicConfig,
    isFetching: fetchingPublicConfig,
    isError: publicConfigError,
    refetch: refetchPublicConfig,
  } = usePublicConfig(debouncedTenantCode, { silent: true, retry: 3 })
  const warmup = useBackendWarmup({
    hasData: Boolean(publicConfig),
    isFetching: fetchingPublicConfig,
    isError: publicConfigError,
    refetch: refetchPublicConfig,
  })
  const demoMode = Boolean(publicConfig?.demoMode || isEnvDemoMode())
  const socialEnabled = hasFeature(publicConfig, 'social')
  const notifyEnabled = hasFeature(publicConfig, 'notify')
  const registerEnabled =
    notifyEnabled &&
    publicConfig?.params?.['security.register.enabled'] === 'true'
  const tenantSearch = activeTenantCode.trim()
    ? { tenant: activeTenantCode.trim() }
    : {}

  const { data: providers = [] } = useQuery({
    queryKey: ['oauth-providers'],
    queryFn: socialApi.listOAuthProviders,
    enabled: socialEnabled,
    staleTime: 60_000,
  })

  const startOAuth = async (providerKey: string) => {
    try {
      await startOAuthFlow({
        providerKey,
        mode: 'login',
        tenantCode: activeTenantCode,
        redirectTo: redirect,
      })
    } catch (e) {
      handleServerError(e)
    }
  }

  return (
    <AuthLayout tenantCode={debouncedTenantCode}>
      <Card className='w-full max-w-sm gap-4'>
        <CardHeader>
          <CardTitle className='text-lg tracking-tight'>
            {t('auth.signInTitle')}
          </CardTitle>
          <CardDescription>{t('auth.signInDesc')}</CardDescription>
        </CardHeader>
        <CardContent className='space-y-4'>
          <WarmupStatusBanner
            phase={warmup.phase}
            elapsedSeconds={warmup.elapsedSeconds}
            onRetry={warmup.retry}
          />
          <UserAuthForm
            redirectTo={redirect}
            tenantCode={debouncedTenantCode}
            demoMode={demoMode}
            onTenantCodeChange={setActiveTenantCode}
          />
          {socialEnabled && providers.length > 0 && (
            <div className='space-y-2'>
              <div className='relative flex items-center justify-center text-xs text-muted-foreground'>
                <span className='w-full border-t' />
                <span className='bg-card px-2 whitespace-nowrap'>
                  {t('social.orContinueWith')}
                </span>
                <span className='w-full border-t' />
              </div>
              <div className='grid gap-2'>
                {providers.map((p) => (
                  <Button
                    key={p.key}
                    type='button'
                    variant='outline'
                    className='w-full'
                    onClick={() => void startOAuth(p.key)}
                  >
                    <Globe className='size-4' />
                    {p.label}
                  </Button>
                ))}
              </div>
            </div>
          )}
        </CardContent>
        {notifyEnabled && (
          <CardFooter className='flex items-center justify-between text-xs text-muted-foreground'>
            <Link
              to='/forgot-password'
              search={tenantSearch}
              className='underline hover:text-foreground'
            >
              {t('selfAuth.forgotLink')}
            </Link>
            {registerEnabled && (
              <Link
                to='/sign-up'
                search={tenantSearch}
                className='underline hover:text-foreground'
              >
                {t('selfAuth.signUpLink')}
              </Link>
            )}
          </CardFooter>
        )}
      </Card>
    </AuthLayout>
  )
}
