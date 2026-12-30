import { createFileRoute } from '@tanstack/react-router'
import { ApiLogsPage } from '@/features/monitor/api-logs'

export const Route = createFileRoute('/_authenticated/monitor/api-logs')({
  component: ApiLogsPage,
})
