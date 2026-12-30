import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { jobApi, type JobQuery } from '@/api'
import { History, Pencil, Play, Plus, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Job, Status } from '@/api/types'
import { formatDateTime } from '@/lib/format'
import { useListQuery } from '@/hooks/use-list-query'
import { usePermission } from '@/hooks/use-permission'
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
import { Switch } from '@/components/ui/switch'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { JobFormDialog } from './job-form-dialog'
import { JobLogsDialog } from './job-logs-dialog'

const QUERY_KEY = 'jobs'

export function JobsPage() {
  const { t } = useTranslation()
  const can = usePermission()
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('all')
  const [editing, setEditing] = useState<Job | null | undefined>(undefined)
  const [logsTarget, setLogsTarget] = useState<Job | null | undefined>(
    undefined
  )

  const list = useListQuery<JobQuery, Job>(QUERY_KEY, jobApi.listJobs, {})
  const refresh = () => void qc.invalidateQueries({ queryKey: [QUERY_KEY] })

  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
    })

  const statusMut = useMutation({
    mutationFn: ({ id, status }: { id: string; status: Status }) =>
      jobApi.updateJobStatus(id, status),
    onSuccess: () => {
      toast.success(t('common.statusUpdated'))
      refresh()
    },
  })

  const runMut = useMutation({
    mutationFn: jobApi.runJobNow,
    onSuccess: (log) => {
      if (log.status === 1) {
        toast.success(`${t('jobs.runSuccess')}: ${log.message}`)
      } else {
        toast.error(`${t('jobs.runFailed')}: ${log.message}`)
      }
      refresh()
      void qc.invalidateQueries({
        predicate: (q) =>
          typeof q.queryKey[0] === 'string' &&
          q.queryKey[0].startsWith('job-logs-'),
      })
    },
  })

  const deleteMut = useMutation({
    mutationFn: jobApi.deleteJob,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<Job>[] = [
    {
      key: 'name',
      title: t('jobs.name'),
      render: (r) => <span className='font-medium'>{r.name}</span>,
    },
    {
      key: 'handler',
      title: t('jobs.handler'),
      render: (r) => <code className='text-xs'>{r.handler}</code>,
    },
    {
      key: 'cronExpr',
      title: t('jobs.cronExpr'),
      render: (r) => <code className='text-xs'>{r.cronExpr}</code>,
    },
    {
      key: 'status',
      title: t('common.status'),
      render: (r) =>
        can('monitor:job:update') ? (
          <Switch
            checked={r.status === 1}
            onCheckedChange={(v) =>
              statusMut.mutate({ id: r.id, status: v ? 1 : 2 })
            }
          />
        ) : (
          <Badge variant={r.status === 1 ? 'default' : 'secondary'}>
            {r.status === 1 ? t('jobs.statusRunning') : t('jobs.statusPaused')}
          </Badge>
        ),
    },
    {
      key: 'lastRunAt',
      title: t('jobs.lastRunAt'),
      render: (r) => (r.lastRunAt ? formatDateTime(r.lastRunAt) : '-'),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) => (
        <div className='flex justify-end gap-1'>
          <Can perm='monitor:job:run'>
            <Button
              size='icon'
              variant='ghost'
              title={t('jobs.runNow')}
              disabled={runMut.isPending}
              onClick={() => runMut.mutate(r.id)}
            >
              <Play className='size-4' />
            </Button>
          </Can>
          <Can perm='monitor:job:log'>
            <Button
              size='icon'
              variant='ghost'
              title={t('jobs.logs')}
              onClick={() => setLogsTarget(r)}
            >
              <History className='size-4' />
            </Button>
          </Can>
          <Can perm='monitor:job:update'>
            <Button
              size='icon'
              variant='ghost'
              title={t('common.edit')}
              onClick={() => setEditing(r)}
            >
              <Pencil className='size-4' />
            </Button>
          </Can>
          <Can perm='monitor:job:delete'>
            <ConfirmButton
              title={t('jobs.deleteTitle')}
              description={t('jobs.deleteDesc', { name: r.name })}
              destructive
              onConfirm={() => deleteMut.mutateAsync(r.id)}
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
        title={t('jobs.title')}
        description={t('jobs.description')}
        actions={
          <div className='flex items-center gap-2'>
            <Can perm='monitor:job:log'>
              <Button variant='outline' onClick={() => setLogsTarget(null)}>
                <History className='size-4' />
                {t('jobs.allLogs')}
              </Button>
            </Can>
            <Can perm='monitor:job:create'>
              <Button onClick={() => setEditing(null)}>
                <Plus className='size-4' />
                {t('jobs.create')}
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
            placeholder={t('jobs.searchPlaceholder')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && apply()}
          />
        </div>
        <Select value={status} onValueChange={setStatus}>
          <SelectTrigger className='w-32'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('common.allStatus')}</SelectItem>
            <SelectItem value='1'>{t('jobs.statusRunning')}</SelectItem>
            <SelectItem value='2'>{t('jobs.statusPaused')}</SelectItem>
          </SelectContent>
        </Select>
        <Button onClick={apply}>{t('common.search')}</Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setStatus('all')
            list.search({ keyword: undefined, status: undefined })
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>

      <DataTable
        columns={columns}
        data={list.data?.items ?? []}
        rowKey={(r) => r.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />

      {editing !== undefined && (
        <JobFormDialog
          job={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            refresh()
          }}
        />
      )}

      {logsTarget !== undefined && (
        <JobLogsDialog
          job={logsTarget}
          onClose={() => setLogsTarget(undefined)}
        />
      )}
    </Main>
  )
}
