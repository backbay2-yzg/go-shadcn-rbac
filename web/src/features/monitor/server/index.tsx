import { useQuery } from '@tanstack/react-query'
import { monitorApi } from '@/api'
import { Cpu, Database, MemoryStick, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatBytes, formatDateTime, formatNumber } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Main } from '@/components/layout/main'
import { PageHeader } from '@/components/pro/page-header'

export function ServerMonitorPage() {
  const { t } = useTranslation()
  const { data, isFetching, refetch } = useQuery({
    queryKey: ['server-stats'],
    queryFn: monitorApi.getServerStats,
    refetchInterval: 15_000,
  })

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('monitor.server.title')}
        description={t('monitor.server.description')}
        actions={
          <Button
            variant='outline'
            onClick={() => void refetch()}
            disabled={isFetching}
          >
            <RefreshCw
              className={`size-4 ${isFetching ? 'animate-spin' : ''}`}
            />
            {t('common.refresh')}
          </Button>
        }
      />

      {data && (
        <div className='grid gap-4 lg:grid-cols-3'>
          <Card>
            <CardHeader className='flex flex-row items-center justify-between space-y-0'>
              <CardTitle className='text-base'>
                {t('monitor.server.hostRuntime')}
              </CardTitle>
              <Cpu className='size-4 text-muted-foreground' />
            </CardHeader>
            <CardContent className='grid gap-2.5 text-sm'>
              <Row
                label={t('monitor.server.hostname')}
                value={data.hostname || '-'}
              />
              <Row
                label={t('monitor.server.osArch')}
                value={`${data.os} / ${data.arch}`}
              />
              <Row
                label={t('monitor.server.cpuCores')}
                value={formatNumber(data.numCpu)}
              />
              <Row
                label={t('monitor.server.goVersion')}
                value={data.goVersion}
              />
              <Row label='PID' value={String(data.pid)} />
              <Row
                label={t('monitor.server.goroutines')}
                value={formatNumber(data.goroutines)}
              />
              <Row
                label={t('monitor.server.startedAt')}
                value={formatDateTime(data.startedAt)}
              />
              <Row
                label={t('monitor.server.uptime')}
                value={`${formatNumber(data.uptimeSec)} s`}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader className='flex flex-row items-center justify-between space-y-0'>
              <CardTitle className='text-base'>
                {t('monitor.server.memoryGc')}
              </CardTitle>
              <MemoryStick className='size-4 text-muted-foreground' />
            </CardHeader>
            <CardContent className='grid gap-2.5 text-sm'>
              <Row
                label={t('monitor.server.alloc')}
                value={formatBytes(data.allocBytes)}
              />
              <Row
                label={t('monitor.server.heapInuse')}
                value={formatBytes(data.heapInuseBytes)}
              />
              <Row
                label={t('monitor.server.sysMem')}
                value={formatBytes(data.sysBytes)}
              />
              <Row
                label={t('monitor.server.totalAlloc')}
                value={formatBytes(data.totalAllocBytes)}
              />
              <Row
                label={t('monitor.server.numGC')}
                value={formatNumber(data.numGC)}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader className='flex flex-row items-center justify-between space-y-0'>
              <CardTitle className='text-base'>
                {t('monitor.server.dbPool')}
              </CardTitle>
              <Database className='size-4 text-muted-foreground' />
            </CardHeader>
            <CardContent className='grid gap-2.5 text-sm'>
              <Row
                label={t('monitor.server.dbDriver')}
                value={data.dbDriver.toUpperCase()}
              />
              <Row
                label={t('monitor.server.openConns')}
                value={formatNumber(data.dbOpenConns)}
              />
              <Row
                label={t('monitor.server.inUseConns')}
                value={formatNumber(data.dbInUse)}
              />
              <Row
                label={t('monitor.server.idleConns')}
                value={formatNumber(data.dbIdle)}
              />
              <Row
                label={t('monitor.server.maxOpenConns')}
                value={formatNumber(data.dbMaxOpenConns)}
              />
              <Row
                label={t('monitor.server.waitCount')}
                value={formatNumber(data.dbWaitCount)}
              />
            </CardContent>
          </Card>
        </div>
      )}
    </Main>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className='flex items-center justify-between gap-2 border-b pb-1.5 last:border-0'>
      <span className='text-muted-foreground'>{label}</span>
      <span className='font-mono text-xs font-medium'>{value}</span>
    </div>
  )
}
