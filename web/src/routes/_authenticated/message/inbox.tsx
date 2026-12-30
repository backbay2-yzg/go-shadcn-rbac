import { createFileRoute } from '@tanstack/react-router'
import { InboxPage } from '@/features/message/inbox'

export const Route = createFileRoute('/_authenticated/message/inbox')({
  component: InboxPage,
})
