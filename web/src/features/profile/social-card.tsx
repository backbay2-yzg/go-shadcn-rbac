import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { socialApi } from '@/api'
import { Globe, Link2, Unlink } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatDateTime } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { startOAuthFlow } from '@/lib/session'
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
import { ConfirmButton } from '@/components/pro/dialogs'

export function SocialBindingsCard() {
  const enabled = useFeature('social')
  const { t } = useTranslation()
  const qc = useQueryClient()

  const { data: bindings = [] } = useQuery({
    queryKey: ['my-socials'],
    queryFn: socialApi.listMySocials,
    enabled,
  })
  const { data: providers = [] } = useQuery({
    queryKey: ['oauth-providers'],
    queryFn: socialApi.listOAuthProviders,
    enabled,
  })

  const unbindMut = useMutation({
    mutationFn: socialApi.unbindMySocial,
    onSuccess: () => {
      toast.success(t('social.unbindSuccess'))
      void qc.invalidateQueries({ queryKey: ['my-socials'] })
    },
  })

  if (!enabled) return null

  const startBind = async (providerKey: string) => {
    try {
      await startOAuthFlow({ providerKey, mode: 'bind' })
    } catch (e) {
      handleServerError(e)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className='flex items-center gap-2'>
          <Globe className='size-4' />
          {t('social.bindingsTitle')}
        </CardTitle>
        <CardDescription>{t('social.bindingsDesc')}</CardDescription>
      </CardHeader>
      <CardContent className='space-y-3'>
        {providers.length > 0 && (
          <div className='flex flex-wrap gap-2'>
            {providers.map((p) => (
              <Button
                key={p.key}
                size='sm'
                variant='outline'
                onClick={() => void startBind(p.key)}
              >
                <Link2 className='size-3.5' />
                {t('social.bindProvider', { name: p.label })}
              </Button>
            ))}
          </div>
        )}
        {bindings.length === 0 ? (
          <p className='text-sm text-muted-foreground'>
            {t('social.noBindings')}
          </p>
        ) : (
          <div className='divide-y rounded-md border'>
            {bindings.map((b) => (
              <div
                key={b.id}
                className='flex items-center justify-between gap-2 p-3 text-sm'
              >
                <div className='space-y-0.5'>
                  <div className='flex items-center gap-2'>
                    <Badge variant='outline'>{b.provider}</Badge>
                    <span className='font-medium'>
                      {b.nickname || b.email || b.openId}
                    </span>
                  </div>
                  <div className='text-xs text-muted-foreground'>
                    {b.email ? `${b.email} · ` : ''}
                    {formatDateTime(b.createdAt)}
                  </div>
                </div>
                <ConfirmButton
                  title={t('social.unbind')}
                  description={t('social.unbindConfirm', {
                    provider: b.provider,
                  })}
                  destructive
                  onConfirm={() => unbindMut.mutateAsync(b.id)}
                >
                  <Button
                    size='sm'
                    variant='ghost'
                    className='text-destructive'
                  >
                    <Unlink className='size-3.5' />
                    {t('social.unbind')}
                  </Button>
                </ConfirmButton>
              </div>
            ))}
          </div>
        )}
      </CardContent>
    </Card>
  )
}
