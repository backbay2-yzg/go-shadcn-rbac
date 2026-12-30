import { createFileRoute } from '@tanstack/react-router'
import { ApiDocsPage } from '@/features/devtools/api-docs'

export const Route = createFileRoute('/_authenticated/devtools/api-docs')({
  component: ApiDocsPage,
})
