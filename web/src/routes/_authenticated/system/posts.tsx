import { createFileRoute } from '@tanstack/react-router'
import { PostsPage } from '@/features/system/posts'

export const Route = createFileRoute('/_authenticated/system/posts')({
  component: PostsPage,
})
