import { createFileRoute } from '@tanstack/react-router'
import { OnlineSessionsPage } from '@/features/monitor/online'

export const Route = createFileRoute('/_authenticated/monitor/online')({
  component: OnlineSessionsPage,
})
