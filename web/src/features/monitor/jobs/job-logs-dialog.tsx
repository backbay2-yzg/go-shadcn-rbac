import { jobApi, type JobLogQuery } from '@/api'
import { useTranslation } from 'react-i18next'
import type { Job, JobLog } from '@/api/types'
import { formatDateTime, formatNumber } from '@/lib/format'
import { useListQuery } from '@/hooks/use-list-query'
import { Badge } from '@/components/ui/badge'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { DataTable, type Column } from '@/components/pro/data-table'

export function JobLogsDialog({
  job,
  onClose,
}: {
  job: Job | null
  onClose: () => void
}) {
  const { t } = useTranslation()
  const list = useListQuery<JobLogQuery, JobLog>(
    `job-logs-${job?.id ?? 'all'}`,
    jobApi.listJobLogs,
    job ? { jobId: job.id } : {}
  )

  const columns: Column<JobLog>[] = [
    { key: 'jobName', title: t('jobs.name') },
    {
      key: 'triggerType',
      title: t('jobs.triggerType'),
      render: (r) => (
        <Badge variant='outline'>
          {r.triggerType === 'manual'
            ? t('jobs.triggerManual')
            : t('jobs.triggerCron')}
        </Badge>
      ),
    },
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
      key: 'durationMs',
      title: t('jobs.duration'),
      render: (r) => `${formatNumber(r.durationMs)} ms`,
    },
    {
      key: 'message',
      title: t('jobs.output'),
      render: (r) => (
        <code className='block max-w-72 truncate text-xs' title={r.message}>
          {r.message || '-'}
        </code>
      ),
    },
    {
      key: 'startedAt',
      title: t('jobs.startedAt'),
      render: (r) => formatDateTime(r.startedAt),
    },
  ]

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-4xl'>
        <DialogHeader>
          <DialogTitle>
            {job
              ? t('jobs.logsTitleFor', { name: job.name })
              : t('jobs.allLogsTitle')}
          </DialogTitle>
          <DialogDescription>{t('jobs.logsDesc')}</DialogDescription>
        </DialogHeader>
        <DataTable
          columns={columns}
          data={list.data?.items ?? []}
          rowKey={(r) => r.id}
          loading={list.isFetching}
          pagination={list.pagination}
        />
      </DialogContent>
    </Dialog>
  )
}
