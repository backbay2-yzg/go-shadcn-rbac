import { createFileRoute } from '@tanstack/react-router'
import { OAuthCallback } from '@/features/auth/oauth-callback'

export const Route = createFileRoute('/(auth)/oauth/callback')({
  component: OAuthCallback,
})
