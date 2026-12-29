import { useNavigate } from '@tanstack/react-router'
import { authApi } from '@/api'
import { useAuthStore } from '@/stores/auth-store'
import { useTabsStore } from '@/stores/tabs-store'
import { ConfirmDialog } from '@/components/confirm-dialog'

interface SignOutDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function SignOutDialog({ open, onOpenChange }: SignOutDialogProps) {
  const navigate = useNavigate()

  const handleSignOut = async () => {
    try {
      await authApi.logout()
    } catch {
      // 会话可能已失效，忽略
    }
    useAuthStore.getState().reset()
    useTabsStore.getState().reset()
    navigate({ to: '/sign-in', replace: true })
  }

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title='退出登录'
      desc='确定要退出当前账号吗？'
      confirmText='退出'
      cancelBtnText='取消'
      destructive
      handleConfirm={() => void handleSignOut()}
      className='sm:max-w-sm'
    />
  )
}
