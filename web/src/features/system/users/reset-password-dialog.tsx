import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { userApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { User } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import { PasswordField } from '@/components/pro/form-fields'

export function ResetPasswordDialog({
  user,
  onClose,
}: {
  user: User
  onClose: () => void
}) {
  const { t } = useTranslation()
  const schema = useMemo(
    () =>
      z
        .object({
          password: z.string().min(6, t('validation.minPassword')).max(64),
          confirm: z.string(),
        })
        .refine((v) => v.password === v.confirm, {
          path: ['confirm'],
          message: t('validation.passwordMismatch'),
        }),
    [t]
  )
  const form = useForm<{ password: string; confirm: string }>({
    resolver: zodResolver(schema),
    defaultValues: { password: '', confirm: '' },
  })
  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (pw: string) => userApi.resetUserPassword(user.id, pw),
    onSuccess: () => {
      toast.success(t('users.passwordResetSuccess'))
      onClose()
    },
    onError: (e) => handleServerError(e, form),
  })
  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t('users.resetPwdTitle', { username: user.username })}
      formId='reset-pwd-form'
      submitting={mutation.isPending}
      className='sm:max-w-sm'
    >
      <Form {...form}>
        <form
          id='reset-pwd-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v.password))}
          className='grid gap-4'
        >
          <PasswordField
            control={form.control}
            name='password'
            label={t('users.newPassword')}
            required
          />
          <PasswordField
            control={form.control}
            name='confirm'
            label={t('users.confirmPassword')}
            required
          />
        </form>
      </Form>
    </FormDialog>
  )
}
