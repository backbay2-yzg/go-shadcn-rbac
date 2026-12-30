import { createFileRoute } from '@tanstack/react-router'
import { StorageConfigPage } from '@/features/files/storage'

export const Route = createFileRoute('/_authenticated/files/storage')({
  component: StorageConfigPage,
})
