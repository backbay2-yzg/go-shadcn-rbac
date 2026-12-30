import { z } from 'zod'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { tokenStorage } from '@/lib/token'
import { SignUp } from '@/features/auth/sign-up'

const searchSchema = z.object({
  tenant: z.string().optional(),
})

export const Route = createFileRoute('/(auth)/sign-up')({
  component: SignUp,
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
