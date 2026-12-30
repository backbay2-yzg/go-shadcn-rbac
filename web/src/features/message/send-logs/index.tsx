import { useState } from 'react'
import { notifyApi, type NotifyLogQuery } from '@/api'
import { Eye, Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { NotifyChannelType, NotifyLog, ResultStatus } from '@/api/types'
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
import { Main } from '@/components/layout/main'
import { DataTable, type Column } from '@/components/pro/data-table'
import { FilterBar, PageHeader } from '@/components/pro/page-header'

const QUERY_KEY = 'notify-logs'

export function NotifyLogsPage() {
  const { t } = useTranslation()
  const [keyword, setKeyword] = useState('')
  const [channelType, setChannelType] = useState('all')
  const [status, setStatus] = useState('all')
  const [viewing, setViewing] = useState<NotifyLog | null>(null)

  const list = useListQuery<NotifyLogQuery, NotifyLog>(
    QUERY_KEY,
    notifyApi.listNotifyLogs,
    {}
  )

  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      channelType:
        channelType === 'all' ? undefined : (channelType as NotifyChannelType),
      status: status === 'all' ? undefined : (Number(status) as ResultStatus),
    })

  const columns: Column<NotifyLog>[] = [
    {
      key: 'channelType',
      title: t('notify.channelType'),
      render: (r) => (
        <div className='flex items-center gap-1.5'>
          <Badge variant='secondary'>
            {t(`notify.types.${r.channelType}`)}
          </Badge>
          <Badge variant='outline'>{r.driver}</Badge>
        </div>
      ),
    },
    {
      key: 'templateCode',
      title: t('notify.templates.code'),
      render: (r) => <code className='text-xs'>{r.templateCode}</code>,
    },
    { key: 'locale', title: t('common.language') },
    { key: 'recipient', title: t('notify.recipient') },
    {
      key: 'status',
      title: t('common.status'),
      render: (r) => (
        <Badge variant={r.status === 1 ? 'default' : 'destructive'}>
          {r.status === 1 ? t('jobs.logSuccess') : t('jobs.logFailed')}
        </Badge>
      ),
    },
    {
      key: 'createdAt',
      title: t('common.createdAt'),
      render: (r) => formatDateTime(r.createdAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) => (
        <Button
          size='icon'
          variant='ghost'
          title={t('common.detail')}
          onClick={() => setViewing(r)}
        >
          <Eye className='size-4' />
        </Button>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('notify.logs.title')}
        description={t('notify.logs.description')}
      />

      <FilterBar>
        <div className='relative'>
          <Search className='pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground' />
          <Input
            className='w-60 ps-8'
            placeholder={t('notify.logs.searchPlaceholder')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && apply()}
          />
        </div>
        <Select value={channelType} onValueChange={setChannelType}>
          <SelectTrigger className='w-32'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('common.all')}</SelectItem>
            <SelectItem value='email'>{t('notify.types.email')}</SelectItem>
            <SelectItem value='sms'>{t('notify.types.sms')}</SelectItem>
          </SelectContent>
        </Select>
        <Select value={status} onValueChange={setStatus}>
          <SelectTrigger className='w-32'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('common.allStatus')}</SelectItem>
            <SelectItem value='1'>{t('jobs.logSuccess')}</SelectItem>
            <SelectItem value='2'>{t('jobs.logFailed')}</SelectItem>
          </SelectContent>
        </Select>
        <Button onClick={apply}>{t('common.search')}</Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setChannelType('all')
            setStatus('all')
            list.search({})
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>

      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(r) => r.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />

      <Dialog open={!!viewing} onOpenChange={(o) => !o && setViewing(null)}>
        <DialogContent className='max-w-lg'>
          {viewing && (
            <>
              <DialogHeader>
                <DialogTitle>
                  {viewing.subject || viewing.templateCode}
                </DialogTitle>
                <DialogDescription>
                  {viewing.recipient} · {viewing.driver} ·{' '}
                  {formatDateTime(viewing.createdAt)}
                </DialogDescription>
              </DialogHeader>
              <pre className='max-h-72 overflow-auto rounded-md border bg-muted/30 p-3 text-sm whitespace-pre-wrap'>
                {viewing.content}
              </pre>
              {viewing.errorMessage && (
                <div className='rounded-md border border-destructive bg-destructive/10 p-2 text-xs text-destructive'>
                  {viewing.errorMessage}
                </div>
              )}
            </>
          )}
        </DialogContent>
      </Dialog>
    </Main>
  )
}
