import { z } from 'zod'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { sanitizeRedirect } from '@/lib/session'
import { tokenStorage } from '@/lib/token'
import { SignIn } from '@/features/auth/sign-in'

const searchSchema = z.object({
  redirect: z.string().optional(),
})

export const Route = createFileRoute('/(auth)/sign-in')({
  component: SignIn,
  validateSearch: searchSchema,
  beforeLoad: ({ search }) => {
    const store = useAuthStore.getState()
    // 仅在内存会话已确认有效且持有令牌时自动跳离登录页，避免本地过期令牌触发回环
    if (store.loaded && tokenStorage.getAccess()) {
      const restricted = Boolean(
        store.me?.user.mustChangePwd || store.me?.user.mfaSetupRequired
      )
      const target = restricted
        ? '/profile'
        : (sanitizeRedirect(search.redirect) ?? '/')
      throw redirect({ href: target, replace: true })
    }
  },
})
