import { createFileRoute } from '@tanstack/react-router'
import { DeptsPage } from '@/features/system/depts'

export const Route = createFileRoute('/_authenticated/system/depts')({
  component: DeptsPage,
})
