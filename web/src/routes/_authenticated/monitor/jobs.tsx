import { createFileRoute } from '@tanstack/react-router'
import { JobsPage } from '@/features/monitor/jobs'

export const Route = createFileRoute('/_authenticated/monitor/jobs')({
  component: JobsPage,
})
