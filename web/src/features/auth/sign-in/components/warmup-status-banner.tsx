import { AlertCircle, CheckCircle2, Loader2, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import type { WarmupPhase } from '../use-backend-warmup'

interface WarmupStatusBannerProps {
  phase: WarmupPhase
  elapsedSeconds: number
  onRetry: () => void
}

/** 登录页后端冷启动预热状态条；热实例（idle）时不渲染任何节点。 */
export function WarmupStatusBanner({
  phase,
  elapsedSeconds,
  onRetry,
}: WarmupStatusBannerProps) {
  const { t } = useTranslation()

  if (phase === 'idle') return null

  if (phase === 'waking') {
    return (
      <div
        role='status'
        className='flex items-start gap-2 rounded-md border border-sky-500/30 bg-sky-500/10 px-3 py-2 text-xs text-sky-900 dark:text-sky-200'
      >
        <Loader2 className='mt-0.5 size-3.5 shrink-0 animate-spin' />
        <span>{t('auth.backendWaking', { seconds: elapsedSeconds })}</span>
      </div>
    )
  }

  if (phase === 'ready') {
    return (
      <div
        role='status'
        className='flex items-center gap-2 rounded-md border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-900 dark:text-emerald-200'
      >
        <CheckCircle2 className='size-3.5 shrink-0' />
        <span>{t('auth.backendReady')}</span>
      </div>
    )
  }

  return (
    <div
      role='alert'
      className='flex items-center justify-between gap-2 rounded-md border border-amber-500/35 bg-amber-500/10 px-3 py-2 text-xs text-amber-900 dark:text-amber-200'
    >
      <div className='flex items-start gap-2'>
        <AlertCircle className='mt-0.5 size-3.5 shrink-0' />
        <span>{t('auth.backendWakeFailed')}</span>
      </div>
      <Button
        type='button'
        size='sm'
        variant='outline'
        className='h-6 shrink-0 px-2 text-xs'
        onClick={onRetry}
      >
        <RefreshCw className='size-3' />
        {t('auth.retryConnect')}
      </Button>
    </div>
  )
}
