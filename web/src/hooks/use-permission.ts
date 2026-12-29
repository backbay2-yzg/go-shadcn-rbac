import { useAuthStore } from '@/stores/auth-store'

/**
 * 权限判断 Hook。
 *
 *   const can = usePermission()
 *   can('system:user:create')
 */
export function usePermission() {
  // 订阅 me，保证权限变化时组件重新渲染
  useAuthStore((s) => s.me)
  const hasPerm = useAuthStore((s) => s.hasPerm)
  return hasPerm
}
