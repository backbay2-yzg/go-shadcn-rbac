import { createFileRoute } from '@tanstack/react-router'
import { NoticesPage } from '@/features/message/notices'

export const Route = createFileRoute('/_authenticated/message/notices')({
  component: NoticesPage,
})
