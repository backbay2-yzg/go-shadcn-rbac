import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { monitorApi } from '@/api'
import { Download, Eye, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { LoginLog, ResultStatus } from '@/api/types'
import { formatDateTime } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useListQuery } from '@/hooks/use-list-query'
import { usePermission } from '@/hooks/use-permission'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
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
import { DictBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'

const QUERY_KEY = 'login-logs'

export function LoginLogsPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const can = usePermission()
  const [username, setUsername] = useState('')
  const [status, setStatus] = useState('all')
  const [selected, setSelected] = useState<string[]>([])
  const [detail, setDetail] = useState<LoginLog>()

  const list = useListQuery<
    { username?: string; status?: ResultStatus },
    LoginLog
  >(QUERY_KEY, monitorApi.listLoginLogs, {})

  const refresh = () => {
    setSelected([])
    void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
  }

  const currentFilters = () => ({
    username: username.trim() || undefined,
    status: status === 'all' ? undefined : (Number(status) as ResultStatus),
  })

  const apply = () => {
    setSelected([])
    list.search(currentFilters())
  }

  const batchDelMut = useMutation({
    mutationFn: monitorApi.batchDeleteLoginLogs,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const clearMut = useMutation({
    mutationFn: monitorApi.clearLoginLogs,
    onSuccess: () => {
      toast.success(t('monitor.logsCleared'))
      refresh()
    },
  })

  const columns: Column<LoginLog>[] = [
    {
      key: 'username',
      title: t('monitor.loginLogs.username'),
      render: (l) => <span className='font-medium'>{l.username}</span>,
    },
    {
      key: 'status',
      title: t('monitor.loginLogs.result'),
      width: 'w-24',
      render: (l) => <DictBadge type='sys_login_status' value={l.status} />,
    },
    { key: 'message', title: t('monitor.loginLogs.message') },
    { key: 'ip', title: t('monitor.loginLogs.ip') },
    {
      key: 'userAgent',
      title: t('monitor.loginLogs.userAgent'),
      render: (l) => (
        <span
          className='block max-w-72 truncate text-xs text-muted-foreground'
          title={l.userAgent}
        >
          {l.userAgent || '-'}
        </span>
      ),
    },
    {
      key: 'createdAt',
      title: t('monitor.loginLogs.time'),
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
        title={t('monitor.loginLogs.title')}
        description={t('monitor.loginLogs.description')}
        actions={
          <div className='flex flex-wrap items-center gap-2'>
            <Can perm='monitor:loginLog:export'>
              <Button
                variant='outline'
                onClick={() =>
                  void monitorApi
                    .exportLoginLogs(list.filters)
                    .catch((e) => handleServerError(e))
                }
              >
                <Download className='size-4' />
                {t('common.exportCsv')}
              </Button>
            </Can>
            {selected.length > 0 && (
              <Can perm='monitor:loginLog:delete'>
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
            <Can perm='monitor:loginLog:delete'>
              <ConfirmButton
                title={t('common.clearAll')}
                description={t('monitor.loginLogs.clearConfirm')}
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
          placeholder={t('monitor.loginLogs.username')}
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-56'
        />
        <Select value={status} onValueChange={setStatus}>
          <SelectTrigger className='w-32'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>
              {t('monitor.loginLogs.allResults')}
            </SelectItem>
            <SelectItem value='1'>{t('monitor.loginLogs.success')}</SelectItem>
            <SelectItem value='2'>{t('monitor.loginLogs.failed')}</SelectItem>
          </SelectContent>
        </Select>
        <Button onClick={apply}>
          <Search /> {t('common.search')}
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setUsername('')
            setStatus('all')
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
        selectedKeys={can('monitor:loginLog:delete') ? selected : undefined}
        onSelectedKeysChange={
          can('monitor:loginLog:delete') ? setSelected : undefined
        }
      />

      <Dialog open={!!detail} onOpenChange={(o) => !o && setDetail(undefined)}>
        <DialogContent className='sm:max-w-lg'>
          <DialogHeader>
            <DialogTitle>{t('monitor.loginLogs.detailTitle')}</DialogTitle>
          </DialogHeader>
          {detail && (
            <div className='grid gap-3 text-sm'>
              <div className='grid grid-cols-2 gap-2'>
                <Info
                  label={t('monitor.loginLogs.username')}
                  value={detail.username}
                />
                <Info
                  label={t('monitor.loginLogs.time')}
                  value={formatDateTime(detail.createdAt)}
                />
                <Info label={t('monitor.loginLogs.ip')} value={detail.ip} />
                <Info
                  label={t('monitor.loginLogs.message')}
                  value={detail.message || '-'}
                />
              </div>
              <div>
                <div className='mb-1 text-xs text-muted-foreground'>
                  {t('monitor.loginLogs.userAgent')}
                </div>
                <pre className='overflow-auto rounded-md border bg-muted/40 p-2 text-xs whitespace-pre-wrap'>
                  {detail.userAgent || '-'}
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
