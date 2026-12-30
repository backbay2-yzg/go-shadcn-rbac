import { createFileRoute } from '@tanstack/react-router'
import { FilesListPage } from '@/features/files/list'

export const Route = createFileRoute('/_authenticated/files/list')({
  component: FilesListPage,
})
