import { createFileRoute } from '@tanstack/react-router'
import { DictsPage } from '@/features/system/dicts'

export const Route = createFileRoute('/_authenticated/system/dicts')({
  component: DictsPage,
})
