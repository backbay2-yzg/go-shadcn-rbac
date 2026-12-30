import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { messageApi, type MessageQuery } from '@/api'
import { CheckCheck, Eye, Mail, Search, Send, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { MessageItem } from '@/api/types'
import { formatDateTime } from '@/lib/format'
import { useListQuery } from '@/hooks/use-list-query'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { SendMessageDialog } from './send-message-dialog'

const QUERY_KEY = 'messages'

export function InboxPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [category, setCategory] = useState('all')
  const [readFilter, setReadFilter] = useState('all')
  const [viewing, setViewing] = useState<MessageItem | null>(null)
  const [sending, setSending] = useState(false)

  const list = useListQuery<MessageQuery, MessageItem>(
    QUERY_KEY,
    messageApi.listMessages,
    {}
  )

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    void qc.invalidateQueries({ queryKey: ['inbox-unread'] })
  }

  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      category:
        category === 'all' ? undefined : (category as MessageQuery['category']),
      unreadOnly: readFilter === 'unread' ? true : undefined,
    })

  const markReadMut = useMutation({
    mutationFn: messageApi.markMessageRead,
    onSuccess: refresh,
  })

  const markAllMut = useMutation({
    mutationFn: messageApi.markAllMessagesRead,
    onSuccess: () => {
      toast.success(t('messages.allReadDone'))
      refresh()
    },
  })

  const deleteMut = useMutation({
    mutationFn: messageApi.deleteMessage,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const openMessage = (item: MessageItem) => {
    setViewing(item)
    if (!item.read) {
      markReadMut.mutate(item.id)
    }
  }

  const columns: Column<MessageItem>[] = [
    {
      key: 'title',
      title: t('messages.subject'),
      render: (m) => (
        <button
          type='button'
          className='flex items-center gap-2 text-start hover:underline'
          onClick={() => openMessage(m)}
        >
          {!m.read && (
            <span className='size-2 shrink-0 rounded-full bg-primary' />
          )}
          <span className={m.read ? 'text-muted-foreground' : 'font-medium'}>
            {m.title}
          </span>
        </button>
      ),
    },
    {
      key: 'category',
      title: t('messages.category'),
      render: (m) => (
        <Badge variant='outline'>
          {t(`messages.categories.${m.category}`)}
        </Badge>
      ),
    },
    {
      key: 'senderName',
      title: t('messages.sender'),
      render: (m) => m.senderName || t('messages.systemSender'),
    },
    {
      key: 'read',
      title: t('common.status'),
      render: (m) => (
        <Badge variant={m.read ? 'secondary' : 'default'}>
          {m.read ? t('messages.read') : t('messages.unread')}
        </Badge>
      ),
    },
    {
      key: 'createdAt',
      title: t('common.createdAt'),
      render: (m) => formatDateTime(m.createdAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (m) => (
        <div className='flex justify-end gap-1'>
          <Button
            size='icon'
            variant='ghost'
            title={t('common.detail')}
            onClick={() => openMessage(m)}
          >
            <Eye className='size-4' />
          </Button>
          <Can perm='message:inbox:delete'>
            <ConfirmButton
              title={t('common.delete')}
              description={t('messages.deleteConfirm')}
              destructive
              onConfirm={() => deleteMut.mutateAsync(m.id)}
            >
              <Button size='icon' variant='ghost' title={t('common.delete')}>
                <Trash2 className='size-4 text-destructive' />
              </Button>
            </ConfirmButton>
          </Can>
        </div>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('messages.title')}
        description={t('messages.description')}
        actions={
          <div className='flex items-center gap-2'>
            <Button
              variant='outline'
              disabled={markAllMut.isPending}
              onClick={() => markAllMut.mutate()}
            >
              <CheckCheck className='size-4' />
              {t('messages.markAllRead')}
            </Button>
            <Can perm='message:inbox:send'>
              <Button onClick={() => setSending(true)}>
                <Send className='size-4' />
                {t('messages.send')}
              </Button>
            </Can>
          </div>
        }
      />

      <FilterBar>
        <div className='relative'>
          <Search className='pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground' />
          <Input
            className='w-64 ps-8'
            placeholder={t('messages.searchPlaceholder')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && apply()}
          />
        </div>
        <Select value={category} onValueChange={setCategory}>
          <SelectTrigger className='w-36'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('messages.allCategories')}</SelectItem>
            <SelectItem value='system'>
              {t('messages.categories.system')}
            </SelectItem>
            <SelectItem value='notice'>
              {t('messages.categories.notice')}
            </SelectItem>
            <SelectItem value='security'>
              {t('messages.categories.security')}
            </SelectItem>
          </SelectContent>
        </Select>
        <Select value={readFilter} onValueChange={setReadFilter}>
          <SelectTrigger className='w-32'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('common.all')}</SelectItem>
            <SelectItem value='unread'>{t('messages.unreadOnly')}</SelectItem>
          </SelectContent>
        </Select>
        <Button onClick={apply}>{t('common.search')}</Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setCategory('all')
            setReadFilter('all')
            list.search({})
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>

      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(m) => m.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />

      <Dialog open={!!viewing} onOpenChange={(o) => !o && setViewing(null)}>
        <DialogContent className='max-w-lg'>
          {viewing && (
            <>
              <DialogHeader>
                <DialogTitle className='flex items-center gap-2'>
                  <Mail className='size-4' />
                  {viewing.title}
                </DialogTitle>
                <DialogDescription className='flex items-center gap-2'>
                  <Badge variant='outline'>
                    {t(`messages.categories.${viewing.category}`)}
                  </Badge>
                  <span>
                    {viewing.senderName || t('messages.systemSender')}
                  </span>
                  <span>·</span>
                  <span>{formatDateTime(viewing.createdAt)}</span>
                </DialogDescription>
              </DialogHeader>
              <div className='max-h-80 overflow-y-auto rounded-md border bg-muted/20 p-4 text-sm whitespace-pre-wrap'>
                {viewing.content}
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>

      {sending && (
        <SendMessageDialog
          onClose={() => setSending(false)}
          onSent={() => {
            setSending(false)
            refresh()
          }}
        />
      )}
    </Main>
  )
}
