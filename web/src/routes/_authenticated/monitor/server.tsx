import { createFileRoute } from '@tanstack/react-router'
import { ServerMonitorPage } from '@/features/monitor/server'

export const Route = createFileRoute('/_authenticated/monitor/server')({
  component: ServerMonitorPage,
})
