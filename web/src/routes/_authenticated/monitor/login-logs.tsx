import { createFileRoute } from '@tanstack/react-router'
import { LoginLogsPage } from '@/features/monitor/login-logs'

export const Route = createFileRoute('/_authenticated/monitor/login-logs')({
  component: LoginLogsPage,
})
