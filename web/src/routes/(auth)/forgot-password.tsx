import { z } from 'zod'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { tokenStorage } from '@/lib/token'
import { ForgotPassword } from '@/features/auth/forgot-password'

const searchSchema = z.object({
  tenant: z.string().optional(),
})

export const Route = createFileRoute('/(auth)/forgot-password')({
  component: ForgotPassword,
  validateSearch: searchSchema,
  beforeLoad: () => {
    const store = useAuthStore.getState()
    if (store.loaded && tokenStorage.getAccess()) {
      const restricted = Boolean(
        store.me?.user.mustChangePwd || store.me?.user.mfaSetupRequired
      )
      throw redirect({ href: restricted ? '/profile' : '/', replace: true })
    }
  },
})
