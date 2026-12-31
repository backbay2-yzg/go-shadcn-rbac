import { useState } from 'react'
import { monitorApi } from '@/api'
import { Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { APIAccessLog } from '@/api/types'
import { formatDateTime, formatNumber } from '@/lib/format'
import { useListQuery } from '@/hooks/use-list-query'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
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

export function ApiLogsPage() {
  const { t } = useTranslation()
  const [keyword, setKeyword] = useState('')
  const [method, setMethod] = useState('all')
  const [minStatus, setMinStatus] = useState('all')

  const list = useListQuery<
    { keyword?: string; method?: string; minStatus?: number },
    APIAccessLog
  >('api-logs', monitorApi.listApiLogs, {})

  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      method: method === 'all' ? undefined : method,
      minStatus: minStatus === 'all' ? undefined : Number(minStatus),
    })

  const columns: Column<APIAccessLog>[] = [
    {
      key: 'method',
      title: t('monitor.operationLogs.method'),
      width: 'w-20',
      render: (r) => <Badge variant='outline'>{r.method}</Badge>,
    },
    {
      key: 'path',
      title: t('monitor.operationLogs.path'),
      render: (r) => <code className='text-xs'>{r.path}</code>,
    },
    {
      key: 'statusCode',
      title: 'HTTP',
      width: 'w-20',
      render: (r) => (
        <Badge variant={r.statusCode >= 400 ? 'destructive' : 'secondary'}>
          {r.statusCode}
        </Badge>
      ),
    },
    {
      key: 'latencyMs',
      title: t('monitor.operationLogs.latency'),
      render: (r) => `${formatNumber(r.latencyMs)} ms`,
    },
    { key: 'username', title: t('monitor.operationLogs.operator') },
    { key: 'ip', title: t('monitor.operationLogs.ip') },
    {
      key: 'traceId',
      title: 'Trace ID',
      render: (r) => (
        <code className='text-xs text-muted-foreground'>
          {r.traceId ? r.traceId.slice(0, 16) : '-'}
        </code>
      ),
    },
    {
      key: 'createdAt',
      title: t('monitor.operationLogs.time'),
      render: (r) => formatDateTime(r.createdAt),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('monitor.apiLogs.title')}
        description={t('monitor.apiLogs.description')}
      />
      <FilterBar>
        <div className='relative'>
          <Search className='pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground' />
          <Input
            className='w-64 ps-8'
            placeholder={t('monitor.apiLogs.searchPlaceholder')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && apply()}
          />
        </div>
        <Select value={method} onValueChange={setMethod}>
          <SelectTrigger className='w-28'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('common.all')}</SelectItem>
            <SelectItem value='GET'>GET</SelectItem>
            <SelectItem value='POST'>POST</SelectItem>
            <SelectItem value='PUT'>PUT</SelectItem>
            <SelectItem value='DELETE'>DELETE</SelectItem>
          </SelectContent>
        </Select>
        <Select value={minStatus} onValueChange={setMinStatus}>
          <SelectTrigger className='w-32'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('common.allStatus')}</SelectItem>
            <SelectItem value='400'>4xx / 5xx</SelectItem>
            <SelectItem value='500'>5xx</SelectItem>
          </SelectContent>
        </Select>
        <Button onClick={apply}>{t('common.search')}</Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setMethod('all')
            setMinStatus('all')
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
    </Main>
  )
}
