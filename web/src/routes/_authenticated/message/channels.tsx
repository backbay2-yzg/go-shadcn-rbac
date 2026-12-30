import { createFileRoute } from '@tanstack/react-router'
import { NotifyChannelsPage } from '@/features/message/channels'

export const Route = createFileRoute('/_authenticated/message/channels')({
  component: NotifyChannelsPage,
})
