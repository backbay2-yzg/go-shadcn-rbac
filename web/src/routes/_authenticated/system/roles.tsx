import { createFileRoute } from '@tanstack/react-router'
import { RolesPage } from '@/features/system/roles'

export const Route = createFileRoute('/_authenticated/system/roles')({
  component: RolesPage,
})
