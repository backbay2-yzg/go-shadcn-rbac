import { translateMenu } from '@/i18n'
import { ExternalLink } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { Button } from '@/components/ui/button'
import { Main } from '@/components/layout/main'
import {
  findEmbedMenuByUrl,
  isSameOriginUrl,
  isSafeHttpUrl,
} from '@/components/layout/menu-utils'

export function EmbedPage({ url }: { url: string }) {
  const { t } = useTranslation()
  const menus = useAuthStore((s) => s.menus)
  const authorizedMenu = findEmbedMenuByUrl(menus, url)
  const safe =
    Boolean(authorizedMenu) && isSafeHttpUrl(url) && !isSameOriginUrl(url)

  return (
    <Main className='flex flex-1 flex-col gap-2'>
      <div className='flex items-center justify-between gap-2 text-xs text-muted-foreground'>
        <span className='truncate font-mono'>
          {safe ? url : t('nav.invalidEmbedUrl')}
        </span>
        {safe && (
          <Button asChild size='sm' variant='outline' className='h-7'>
            <a href={url} target='_blank' rel='noopener noreferrer'>
              <ExternalLink className='size-3.5' />
              {t('nav.openExternal')}
            </a>
          </Button>
        )}
      </div>
      {safe ? (
        <iframe
          src={url}
          title={
            authorizedMenu
              ? translateMenu(authorizedMenu.title, authorizedMenu.i18nKey)
              : url
          }
          sandbox='allow-scripts allow-forms allow-popups'
          referrerPolicy='no-referrer'
          className='min-h-[75vh] w-full flex-1 rounded-md border bg-background'
        />
      ) : (
        <div className='flex min-h-[50vh] items-center justify-center rounded-md border text-sm text-muted-foreground'>
          {t('nav.invalidEmbedUrl')}
        </div>
      )}
    </Main>
  )
}
