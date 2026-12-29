import { useQuery } from '@tanstack/react-query'
import { ShieldCheck } from 'lucide-react'
import { publicApi } from '@/api'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { data: cfg } = useQuery({
    queryKey: ['public-config'],
    queryFn: publicApi.getPublicConfig,
    staleTime: Infinity,
  })
  return (
    <div className='container grid h-svh max-w-none items-center justify-center'>
      <div className='mx-auto flex w-full flex-col items-center justify-center space-y-2 py-8 sm:w-96 sm:p-8'>
        <div className='mb-4 flex items-center justify-center gap-2'>
          <div className='flex size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground'>
            <ShieldCheck className='size-4' />
          </div>
          <h1 className='text-xl font-medium'>{cfg?.appName ?? 'RBAC Admin'}</h1>
        </div>
        {children}
      </div>
    </div>
  )
}
