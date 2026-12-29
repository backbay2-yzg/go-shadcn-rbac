import { createFileRoute } from '@tanstack/react-router'
import { OperationLogsPage } from '@/features/monitor/operation-logs'

export const Route = createFileRoute('/_authenticated/monitor/operation-logs')({
  component: OperationLogsPage,
})
