import { createFileRoute } from '@tanstack/react-router'
import { ConfigsPage } from '@/features/system/configs'

export const Route = createFileRoute('/_authenticated/system/configs')({
  component: ConfigsPage,
})
