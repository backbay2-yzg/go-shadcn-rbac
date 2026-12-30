import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { authApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { clearSessionState } from '@/lib/session'
import { ConfirmDialog } from '@/components/confirm-dialog'

interface SignOutDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function SignOutDialog({ open, onOpenChange }: SignOutDialogProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const qc = useQueryClient()

  const handleSignOut = async () => {
    try {
      await authApi.logout()
    } catch {
      // 会话可能已失效，忽略
    }
    clearSessionState(qc)
    navigate({ to: '/sign-in', replace: true })
  }

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('nav.signOutTitle')}
      desc={t('nav.signOutDesc')}
      confirmText={t('nav.signOutConfirm')}
      cancelBtnText={t('common.cancel')}
      destructive
      handleConfirm={() => void handleSignOut()}
      className='sm:max-w-sm'
    />
  )
}
