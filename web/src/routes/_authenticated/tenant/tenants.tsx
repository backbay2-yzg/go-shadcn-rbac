import { createFileRoute } from '@tanstack/react-router'
import { TenantsPage } from '@/features/tenant/tenants'

export const Route = createFileRoute('/_authenticated/tenant/tenants')({
  component: TenantsPage,
})
