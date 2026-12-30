import { createFileRoute } from '@tanstack/react-router'
import { EmbedPage } from '@/features/embed'

export const Route = createFileRoute('/_authenticated/embed')({
  validateSearch: (search: Record<string, unknown>) => ({
    url: typeof search.url === 'string' ? search.url : '',
  }),
  component: function EmbedRoute() {
    const { url } = Route.useSearch()
    return <EmbedPage url={url} />
  },
})
