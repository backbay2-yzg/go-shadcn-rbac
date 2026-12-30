import { createFileRoute } from '@tanstack/react-router'
import { CacheMonitorPage } from '@/features/monitor/cache'

export const Route = createFileRoute('/_authenticated/monitor/cache')({
  component: CacheMonitorPage,
})
