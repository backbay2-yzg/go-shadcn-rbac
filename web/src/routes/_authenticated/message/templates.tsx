import { createFileRoute } from '@tanstack/react-router'
import { NotifyTemplatesPage } from '@/features/message/templates'

export const Route = createFileRoute('/_authenticated/message/templates')({
  component: NotifyTemplatesPage,
})
