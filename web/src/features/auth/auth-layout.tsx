import { useEffect, useState } from 'react'
import { ShieldCheck } from 'lucide-react'
import { usePublicConfig } from '@/hooks/use-public-config'
import { LanguageSwitch } from '@/components/language-switch'

type AuthLayoutProps = {
  children: React.ReactNode
  tenantCode?: string
}

export function AuthLayout({ children, tenantCode }: AuthLayoutProps) {
  const { data: cfg } = usePublicConfig(tenantCode, { silent: true })
  const [failedLogoUrl, setFailedLogoUrl] = useState('')
  const logoUrl = cfg?.params?.['sys.app.logo']?.trim() || ''
  const showLogo = Boolean(logoUrl && logoUrl !== failedLogoUrl)
  const subtitle = cfg?.params?.['sys.login.subtitle']?.trim()

  useEffect(() => {
    const title = cfg?.appName?.trim()
    if (title) document.title = title
  }, [cfg?.appName])

  return (
    <div className='relative container grid h-svh max-w-none items-center justify-center'>
      <div className='absolute end-4 top-4'>
        <LanguageSwitch />
      </div>
      <div className='mx-auto flex w-full flex-col items-center justify-center space-y-2 py-8 sm:w-96 sm:p-8'>
        <div className='mb-4 flex flex-col items-center gap-1'>
          <div className='flex items-center justify-center gap-2'>
            {showLogo ? (
              <img
                src={logoUrl}
                alt={cfg?.appName ?? 'Logo'}
                onError={() => setFailedLogoUrl(logoUrl)}
                className='size-8 rounded-lg object-contain'
              />
            ) : (
              <div className='flex size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground'>
                <ShieldCheck className='size-4' />
              </div>
            )}
            <h1 className='text-xl font-medium'>
              {cfg?.appName ?? 'RBAC Admin'}
            </h1>
          </div>
          {subtitle && (
            <p className='text-xs text-muted-foreground'>{subtitle}</p>
          )}
        </div>
        {children}
      </div>
    </div>
  )
}
