import { createFileRoute } from '@tanstack/react-router'
import { TenantPackagesPage } from '@/features/tenant/packages'

export const Route = createFileRoute('/_authenticated/tenant/packages')({
  component: TenantPackagesPage,
})
