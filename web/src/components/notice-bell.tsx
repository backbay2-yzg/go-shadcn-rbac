import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { fileApi, noticeApi } from '@/api'
import { Bell, Download, Paperclip } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { NoticeAttachment, PublishedNotice } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { triggerUrlDownload } from '@/lib/download'
import { formatDateTime } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useFeature } from '@/hooks/use-public-config'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { ScrollArea } from '@/components/ui/scroll-area'
import { SimpleMarkdown } from '@/components/simple-markdown'

export function NoticeBell() {
  const enabled = useFeature('notice')
  const { t } = useTranslation()
  const qc = useQueryClient()
  const userId = useAuthStore((s) => s.me?.user.id ?? '')
  const tenantId = useAuthStore((s) => s.me?.tenant.id ?? '')
  const restricted = useAuthStore((s) =>
    Boolean(s.me?.user.mustChangePwd || s.me?.user.mfaSetupRequired)
  )
  const [open, setOpen] = useState(false)
  const [viewing, setViewing] = useState<PublishedNotice | null>(null)

  const { data } = useQuery({
    queryKey: ['published-notices', tenantId, userId],
    queryFn: () => noticeApi.listPublishedNotices({ page: 1, pageSize: 10 }),
    enabled: enabled && Boolean(userId) && !restricted,
    staleTime: 30_000,
  })

  const readMut = useMutation({
    mutationFn: noticeApi.markNoticeRead,
    onSuccess: () =>
      void qc.invalidateQueries({ queryKey: ['published-notices'] }),
  })

  if (!enabled || restricted) return null

  const unread = data?.unreadCount ?? 0
  const items = data?.items ?? []

  const openNotice = (item: PublishedNotice) => {
    setViewing(item)
    setOpen(false)
    if (!item.read) {
      readMut.mutate(item.id)
    }
  }

  const downloadAttachment = async (att: NoticeAttachment) => {
    try {
      const res = await fileApi.getFileDownloadUrl(att.id, true)
      triggerUrlDownload(res.url, att.originalName)
    } catch (e) {
      handleServerError(e)
    }
  }

  return (
    <>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button
            variant='ghost'
            size='icon'
            className='relative rounded-full'
            aria-label={t('notices.bellTitle')}
          >
            <Bell className='size-4' />
            {unread > 0 && (
              <span className='text-destructive-foreground absolute -end-0.5 -top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] font-medium'>
                {unread > 99 ? '99+' : unread}
              </span>
            )}
          </Button>
        </PopoverTrigger>
        <PopoverContent align='end' className='w-80 p-0'>
          <div className='flex items-center justify-between border-b px-4 py-2.5'>
            <span className='text-sm font-medium'>
              {t('notices.bellTitle')}
            </span>
            {unread > 0 && (
              <Badge variant='secondary'>
                {t('notices.unreadCount', { count: unread })}
              </Badge>
            )}
          </div>
          <ScrollArea className='max-h-80'>
            {items.length === 0 ? (
              <div className='py-8 text-center text-sm text-muted-foreground'>
                {t('notices.noPublished')}
              </div>
            ) : (
              <div className='divide-y'>
                {items.map((item) => (
                  <button
                    key={item.id}
                    type='button'
                    onClick={() => openNotice(item)}
                    className='flex w-full flex-col gap-1 px-4 py-3 text-start transition hover:bg-muted/50'
                  >
                    <div className='flex items-center gap-2'>
                      {!item.read && (
                        <span className='size-2 shrink-0 rounded-full bg-primary' />
                      )}
                      <span className='truncate text-sm font-medium'>
                        {item.title}
                      </span>
                    </div>
                    <div className='flex items-center justify-between text-xs text-muted-foreground'>
                      <span>{t(`notices.types.${item.noticeType}`)}</span>
                      <span>
                        {formatDateTime(item.publishedAt || item.createdAt)}
                      </span>
                    </div>
                  </button>
                ))}
              </div>
            )}
          </ScrollArea>
        </PopoverContent>
      </Popover>

      <Dialog open={!!viewing} onOpenChange={(o) => !o && setViewing(null)}>
        <DialogContent className='max-w-xl'>
          {viewing && (
            <>
              <DialogHeader>
                <DialogTitle>{viewing.title}</DialogTitle>
                <DialogDescription className='flex items-center gap-2'>
                  <Badge variant='secondary'>
                    {t(`notices.types.${viewing.noticeType}`)}
                  </Badge>
                  <span>
                    {formatDateTime(viewing.publishedAt || viewing.createdAt)}
                  </span>
                </DialogDescription>
              </DialogHeader>
              <div className='max-h-96 overflow-y-auto rounded-md border bg-muted/20 p-4'>
                <SimpleMarkdown content={viewing.content} />
              </div>
              {viewing.attachments.length > 0 && (
                <div className='grid gap-2'>
                  <span className='text-xs font-medium text-muted-foreground'>
                    {t('notices.attachments')}
                  </span>
                  <div className='flex flex-wrap gap-2'>
                    {viewing.attachments.map((att) => (
                      <Button
                        key={att.id}
                        size='sm'
                        variant='outline'
                        onClick={() => void downloadAttachment(att)}
                      >
                        <Paperclip className='size-3.5' />
                        <span className='max-w-48 truncate'>
                          {att.originalName}
                        </span>
                        <Download className='size-3.5' />
                      </Button>
                    ))}
                  </div>
                </div>
              )}
            </>
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
