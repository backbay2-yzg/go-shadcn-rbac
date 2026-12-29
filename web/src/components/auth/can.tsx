import type { ReactNode } from 'react'
import { usePermission } from '@/hooks/use-permission'

interface CanProps {
  /** 需要的权限码；传数组时满足任意一个即可 */
  perm: string | string[]
  children: ReactNode
  /** 无权限时渲染的内容 */
  fallback?: ReactNode
}

/**
 * 按钮级权限控制：
 *
 *   <Can perm='system:user:create'><Button>新增</Button></Can>
 */
export function Can({ perm, children, fallback = null }: CanProps) {
  const can = usePermission()
  const ok = Array.isArray(perm) ? perm.some((p) => can(p)) : can(perm)
  return <>{ok ? children : fallback}</>
}
