import { createFileRoute } from '@tanstack/react-router'
import { CodegenStudioPage } from '@/features/devtools/codegen'

export const Route = createFileRoute('/_authenticated/devtools/codegen')({
  component: CodegenStudioPage,
})
