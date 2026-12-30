import { createFileRoute } from '@tanstack/react-router'
import { NotifyLogsPage } from '@/features/message/send-logs'

export const Route = createFileRoute('/_authenticated/message/send-logs')({
  component: NotifyLogsPage,
})
