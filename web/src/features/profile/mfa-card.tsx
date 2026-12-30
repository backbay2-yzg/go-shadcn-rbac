import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { authApi } from '@/api'
import { Copy, ShieldCheck, ShieldOff } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { MFASetupResult } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { copyToClipboard } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useFeature } from '@/hooks/use-public-config'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'

export function MFACard() {
  const enabled = useFeature('mfa')
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [setup, setSetup] = useState<MFASetupResult | null>(null)
  const [code, setCode] = useState('')
  const [disableCode, setDisableCode] = useState('')
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null)

  const { data: status } = useQuery({
    queryKey: ['my-mfa'],
    queryFn: authApi.getMyMFAStatus,
    enabled,
  })

  const setupMut = useMutation({
    mutationFn: authApi.setupMyMFA,
    onSuccess: (res) => {
      setSetup(res)
      setCode('')
    },
  })

  const enableMut = useMutation({
    meta: { silent: true },
    mutationFn: (c: string) => authApi.enableMyMFA(c),
    onSuccess: async (res) => {
      setRecoveryCodes(res.recoveryCodes)
      setSetup(null)
      setCode('')
      toast.success(t('mfa.enabledSuccess'))
      void qc.invalidateQueries({ queryKey: ['my-mfa'] })
      await useAuthStore.getState().load({ skipUnauthorized: true })
    },
    onError: (e) => handleServerError(e),
  })

  const disableMut = useMutation({
    meta: { silent: true },
    mutationFn: (c: string) => authApi.disableMyMFA(c),
    onSuccess: async () => {
      setDisableCode('')
      toast.success(t('mfa.disabledSuccess'))
      void qc.invalidateQueries({ queryKey: ['my-mfa'] })
      await useAuthStore.getState().load({ skipUnauthorized: true })
    },
    onError: (e) => handleServerError(e),
  })

  if (!enabled || !status) return null

  const copy = (val: string) => copyToClipboard(val)

  return (
    <Card>
      <CardHeader>
        <div className='flex items-center justify-between gap-2'>
          <div>
            <CardTitle className='flex items-center gap-2'>
              <ShieldCheck className='size-4' />
              {t('mfa.title')}
            </CardTitle>
            <CardDescription>{t('mfa.description')}</CardDescription>
          </div>
          <Badge variant={status.enabled ? 'default' : 'secondary'}>
            {status.enabled ? t('common.enabled') : t('common.disabled')}
          </Badge>
        </div>
      </CardHeader>
      <CardContent className='space-y-4'>
        {status.requiredByRole && !status.enabled && (
          <div className='rounded-md border border-amber-500/60 bg-amber-50/40 p-3 text-xs text-amber-800 dark:bg-amber-950/20 dark:text-amber-300'>
            {t('mfa.requiredByRoleNotice')}
          </div>
        )}

        {recoveryCodes && (
          <div className='space-y-2 rounded-md border border-emerald-500/60 bg-emerald-50/40 p-3 dark:bg-emerald-950/20'>
            <div className='flex items-center justify-between text-xs font-medium'>
              <span>{t('mfa.saveRecoveryCodes')}</span>
              <Button
                size='sm'
                variant='ghost'
                onClick={() => void copy(recoveryCodes.join('\n'))}
              >
                <Copy className='size-3.5' />
                {t('mfa.copyCodes')}
              </Button>
            </div>
            <div className='grid grid-cols-2 gap-1.5 font-mono text-xs sm:grid-cols-4'>
              {recoveryCodes.map((rc) => (
                <div
                  key={rc}
                  className='rounded bg-background px-2 py-1 text-center'
                >
                  {rc}
                </div>
              ))}
            </div>
          </div>
        )}

        {!status.enabled && !setup && (
          <Button
            onClick={() => setupMut.mutate()}
            disabled={setupMut.isPending}
          >
            <ShieldCheck className='size-4' />
            {t('mfa.startSetup')}
          </Button>
        )}

        {setup && (
          <div className='space-y-3 rounded-md border p-3 text-sm'>
            <div className='space-y-1'>
              <div className='text-xs text-muted-foreground'>
                {t('mfa.secretLabel')}
              </div>
              <div className='flex items-center gap-2'>
                <code className='rounded bg-muted px-2 py-1 font-mono text-xs'>
                  {setup.secret}
                </code>
                <Button
                  size='sm'
                  variant='outline'
                  onClick={() => void copy(setup.secret)}
                >
                  <Copy className='size-3.5' />
                </Button>
              </div>
            </div>
            <div className='space-y-1'>
              <div className='text-xs text-muted-foreground'>
                otpauth:// URI
              </div>
              <div className='flex items-center gap-2'>
                <code className='truncate rounded bg-muted px-2 py-1 font-mono text-xs'>
                  {setup.otpauthUri}
                </code>
                <Button
                  size='sm'
                  variant='outline'
                  onClick={() => void copy(setup.otpauthUri)}
                >
                  <Copy className='size-3.5' />
                </Button>
              </div>
            </div>
            <div className='flex items-center gap-2'>
              <Input
                className='max-w-48 font-mono'
                placeholder={t('mfa.codePlaceholder')}
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
              <Button
                disabled={enableMut.isPending || code.trim().length < 6}
                onClick={() => enableMut.mutate(code.trim())}
              >
                {t('mfa.confirmEnable')}
              </Button>
              <Button variant='ghost' onClick={() => setSetup(null)}>
                {t('common.cancel')}
              </Button>
            </div>
          </div>
        )}

        {status.enabled && (
          <div className='space-y-3 text-sm'>
            <div className='text-xs text-muted-foreground'>
              {t('mfa.recoveryRemaining', {
                count: status.recoveryCodesRemaining,
              })}
            </div>
            {!status.requiredByRole && (
              <div className='flex flex-wrap items-center gap-2'>
                <Input
                  className='max-w-52 font-mono'
                  placeholder={t('mfa.disableCodePlaceholder')}
                  value={disableCode}
                  onChange={(e) => setDisableCode(e.target.value)}
                />
                <Button
                  variant='destructive'
                  disabled={
                    disableMut.isPending || disableCode.trim().length < 6
                  }
                  onClick={() => disableMut.mutate(disableCode.trim())}
                >
                  <ShieldOff className='size-4' />
                  {t('mfa.disable')}
                </Button>
              </div>
            )}
          </div>
        )}
      </CardContent>
    </Card>
  )
}
