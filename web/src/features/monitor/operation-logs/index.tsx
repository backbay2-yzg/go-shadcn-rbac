import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { monitorApi } from '@/api'
import { Download, Eye, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { OperationLog } from '@/api/types'
import { formatDateTime, formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useListQuery } from '@/hooks/use-list-query'
import { usePermission } from '@/hooks/use-permission'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'

function prettyJson(raw?: string | null) {
  if (!raw) return '-'
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

export function OperationLogsPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const can = usePermission()
  const [username, setUsername] = useState('')
  const [keyword, setKeyword] = useState('')
  const [selected, setSelected] = useState<string[]>([])
  const [detail, setDetail] = useState<OperationLog>()

  const list = useListQuery<
    { username?: string; keyword?: string },
    OperationLog
  >('operation-logs', monitorApi.listOperationLogs, {})

  const refresh = () => {
    setSelected([])
    void qc.invalidateQueries({ queryKey: ['operation-logs'] })
  }

  const currentFilters = () => ({
    username: username.trim() || undefined,
    keyword: keyword.trim() || undefined,
  })

  const apply = () => {
    setSelected([])
    list.search(currentFilters())
  }

  const batchDelMut = useMutation({
    mutationFn: monitorApi.batchDeleteOperationLogs,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const clearMut = useMutation({
    mutationFn: monitorApi.clearOperationLogs,
    onSuccess: () => {
      toast.success(t('monitor.logsCleared'))
      refresh()
    },
  })

  const columns: Column<OperationLog>[] = [
    {
      key: 'username',
      title: t('monitor.operationLogs.operator'),
      render: (l) => <span className='font-medium'>{l.username}</span>,
    },
    {
      key: 'method',
      title: t('monitor.operationLogs.method'),
      width: 'w-20',
      render: (l) => (
        <Badge variant={l.method === 'DELETE' ? 'destructive' : 'outline'}>
          {l.method}
        </Badge>
      ),
    },
    {
      key: 'path',
      title: t('monitor.operationLogs.path'),
      render: (l) => <code className='text-xs'>{l.path}</code>,
    },
    {
      key: 'operation',
      title: t('monitor.operationLogs.operation'),
      render: (l) => <code className='text-xs'>{l.operation}</code>,
    },
    {
      key: 'bizCode',
      title: t('common.status'),
      width: 'w-24',
      render: (l) =>
        l.bizCode === 0 ? (
          <Badge variant='default'>{t('monitor.operationLogs.success')}</Badge>
        ) : (
          <Badge variant='destructive'>{l.bizCode}</Badge>
        ),
    },
    {
      key: 'latencyMs',
      title: t('monitor.operationLogs.latency'),
      width: 'w-20',
      render: (l) => `${formatNumber(l.latencyMs)} ms`,
    },
    { key: 'ip', title: t('monitor.operationLogs.ip') },
    {
      key: 'createdAt',
      title: t('monitor.operationLogs.time'),
      render: (l) => formatDateTime(l.createdAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (l) => (
        <Button variant='ghost' size='sm' onClick={() => setDetail(l)}>
          <Eye /> {t('common.detail')}
        </Button>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('monitor.operationLogs.title')}
        description={t('monitor.operationLogs.description')}
        actions={
          <div className='flex flex-wrap items-center gap-2'>
            <Can perm='monitor:operLog:export'>
              <Button
                variant='outline'
                onClick={() =>
                  void monitorApi
                    .exportOperationLogs(list.filters)
                    .catch((e) => handleServerError(e))
                }
              >
                <Download className='size-4' />
                {t('common.exportCsv')}
              </Button>
            </Can>
            {selected.length > 0 && (
              <Can perm='monitor:operLog:delete'>
                <ConfirmButton
                  title={t('common.batchDelete')}
                  description={t('monitor.batchDeleteConfirm', {
                    count: selected.length,
                  })}
                  destructive
                  onConfirm={() => batchDelMut.mutateAsync(selected)}
                >
                  <Button variant='destructive'>
                    <Trash2 className='size-4' />
                    {t('common.batchDelete')} ({selected.length})
                  </Button>
                </ConfirmButton>
              </Can>
            )}
            <Can perm='monitor:operLog:delete'>
              <ConfirmButton
                title={t('common.clearAll')}
                description={t('monitor.operationLogs.clearConfirm')}
                destructive
                onConfirm={() => clearMut.mutateAsync()}
              >
                <Button variant='destructive'>
                  <Trash2 className='size-4' />
                  {t('common.clearAll')}
                </Button>
              </ConfirmButton>
            </Can>
          </div>
        }
      />
      <FilterBar>
        <Input
          placeholder={t('monitor.operationLogs.operatorPlaceholder')}
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-44'
        />
        <Input
          placeholder={t('monitor.operationLogs.keywordPlaceholder')}
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-60'
        />
        <Button onClick={apply}>
          <Search /> {t('common.search')}
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setUsername('')
            setKeyword('')
            setSelected([])
            list.search({})
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(l) => l.id}
        loading={list.isFetching}
        pagination={{
          ...list.pagination,
          onChange: (p, s) => {
            setSelected([])
            list.pagination.onChange(p, s)
          },
        }}
        selectedKeys={can('monitor:operLog:delete') ? selected : undefined}
        onSelectedKeysChange={
          can('monitor:operLog:delete') ? setSelected : undefined
        }
      />

      <Dialog open={!!detail} onOpenChange={(o) => !o && setDetail(undefined)}>
        <DialogContent className='sm:max-w-2xl'>
          <DialogHeader>
            <DialogTitle>{t('monitor.operationLogs.detailTitle')}</DialogTitle>
          </DialogHeader>
          {detail && (
            <div className='grid gap-3 text-sm'>
              <div className='grid grid-cols-2 gap-2'>
                <Info
                  label={t('monitor.operationLogs.operator')}
                  value={detail.username}
                />
                <Info
                  label={t('monitor.operationLogs.time')}
                  value={formatDateTime(detail.createdAt)}
                />
                <Info
                  label={t('monitor.operationLogs.request')}
                  value={`${detail.method} ${detail.path}`}
                />
                <Info
                  label={t('monitor.operationLogs.operationId')}
                  value={detail.operation}
                />
                <Info
                  label={t('monitor.operationLogs.permission')}
                  value={detail.permission || '-'}
                />
                <Info
                  label={t('monitor.operationLogs.statusLatency')}
                  value={`HTTP ${detail.statusCode} / code ${detail.bizCode} / ${formatNumber(detail.latencyMs)} ms`}
                />
                <Info label={t('monitor.operationLogs.ip')} value={detail.ip} />
                <Info
                  label={t('monitor.operationLogs.userAgent')}
                  value={detail.userAgent || '-'}
                />
              </div>
              {detail.errorMessage && (
                <div>
                  <div className='mb-1 text-xs font-medium text-destructive'>
                    {t('monitor.operationLogs.errorMessage')}
                  </div>
                  <pre className='overflow-auto rounded-md border bg-destructive/5 p-2 text-xs whitespace-pre-wrap'>
                    {detail.errorMessage}
                  </pre>
                </div>
              )}
              <div>
                <div className='mb-1 text-xs font-medium text-muted-foreground'>
                  {t('monitor.operationLogs.requestBody')}
                </div>
                <pre className='max-h-64 overflow-auto rounded-md border bg-muted/40 p-2 text-xs'>
                  {prettyJson(detail.requestBody)}
                </pre>
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </Main>
  )
}

function Info({ label, value }: { label: string; value: string }) {
  return (
    <div className='min-w-0'>
      <div className='text-xs text-muted-foreground'>{label}</div>
      <div className='truncate font-medium' title={value}>
        {value}
      </div>
    </div>
  )
}
