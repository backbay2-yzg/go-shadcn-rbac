import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { monitorApi } from '@/api'
import { RefreshCw, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { CacheKeyItem } from '@/api/types'
import { formatBytes, formatNumber } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'

export function CacheMonitorPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [prefix, setPrefix] = useState('')
  const [appliedPrefix, setAppliedPrefix] = useState('')

  const { data: stats, isFetching: statsFetching } = useQuery({
    queryKey: ['cache-stats'],
    queryFn: monitorApi.getCacheStats,
  })

  const { data: keys = [], isFetching: keysFetching } = useQuery({
    queryKey: ['cache-keys', appliedPrefix],
    queryFn: () =>
      monitorApi.listCacheKeys({
        prefix: appliedPrefix || undefined,
        limit: 100,
      }),
  })

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ['cache-stats'] })
    void qc.invalidateQueries({ queryKey: ['cache-keys'] })
  }

  const delMut = useMutation({
    mutationFn: monitorApi.deleteCacheKey,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<CacheKeyItem>[] = [
    {
      key: 'key',
      title: t('monitor.cache.key'),
      render: (r) => <code className='text-xs'>{r.key}</code>,
    },
    {
      key: 'ttlSeconds',
      title: 'TTL',
      width: 'w-32',
      render: (r) =>
        r.ttlSeconds < 0
          ? t('common.permanent')
          : `${formatNumber(r.ttlSeconds)} s`,
    },
    {
      key: 'valueSize',
      title: t('monitor.cache.valueSize'),
      width: 'w-28',
      render: (r) => formatBytes(r.valueSize),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) => (
        <Can perm='monitor:cache:delete'>
          <ConfirmButton
            title={t('monitor.cache.deleteTitle')}
            description={t('monitor.cache.deleteDesc', { key: r.key })}
            destructive
            onConfirm={() => delMut.mutateAsync(r.key)}
          >
            <Button size='icon' variant='ghost' title={t('common.delete')}>
              <Trash2 className='size-4 text-destructive' />
            </Button>
          </ConfirmButton>
        </Can>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('monitor.cache.title')}
        description={t('monitor.cache.description')}
        actions={
          <Button
            variant='outline'
            onClick={refresh}
            disabled={statsFetching || keysFetching}
          >
            <RefreshCw
              className={`size-4 ${statsFetching || keysFetching ? 'animate-spin' : ''}`}
            />
            {t('common.refresh')}
          </Button>
        }
      />

      {stats && (
        <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
          <StatCard
            label={t('monitor.cache.driver')}
            value={
              <Badge
                variant={stats.driver === 'redis' ? 'default' : 'secondary'}
              >
                {stats.driver.toUpperCase()} ({stats.version})
              </Badge>
            }
          />
          <StatCard
            label={t('monitor.cache.keyCount')}
            value={formatNumber(stats.keyCount)}
          />
          <StatCard
            label={t('monitor.cache.memoryUsed')}
            value={stats.memoryUsed || '-'}
          />
          <StatCard
            label={t('monitor.cache.uptime')}
            value={`${formatNumber(stats.uptimeSec)} s`}
          />
        </div>
      )}

      <FilterBar>
        <div className='relative'>
          <Search className='pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground' />
          <Input
            className='w-72 ps-8'
            placeholder={t('monitor.cache.prefixPlaceholder')}
            value={prefix}
            onChange={(e) => setPrefix(e.target.value)}
            onKeyDown={(e) =>
              e.key === 'Enter' && setAppliedPrefix(prefix.trim())
            }
          />
        </div>
        <Button onClick={() => setAppliedPrefix(prefix.trim())}>
          {t('common.search')}
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setPrefix('')
            setAppliedPrefix('')
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>

      <DataTable
        columns={columns}
        data={keys}
        rowKey={(r) => r.key}
        loading={keysFetching}
      />
    </Main>
  )
}

function StatCard({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <Card>
      <CardContent className='pt-5'>
        <div className='text-xs text-muted-foreground'>{label}</div>
        <div className='mt-1.5 text-lg font-semibold'>{value}</div>
      </CardContent>
    </Card>
  )
}
