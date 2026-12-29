import { createFileRoute } from '@tanstack/react-router'
import { MenusPage } from '@/features/system/menus'

export const Route = createFileRoute('/_authenticated/system/menus')({
  component: MenusPage,
})
