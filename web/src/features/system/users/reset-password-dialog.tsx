import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { userApi } from '@/api'
import type { User } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import { PasswordField } from '@/components/pro/form-fields'

const schema = z
  .object({
    password: z.string().min(6, '密码至少 6 位').max(64),
    confirm: z.string(),
  })
  .refine((v) => v.password === v.confirm, { path: ['confirm'], message: '两次输入不一致' })

export function ResetPasswordDialog({ user, onClose }: { user: User; onClose: () => void }) {
  const form = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: { password: '', confirm: '' },
  })
  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (pw: string) => userApi.resetUserPassword(user.id, pw),
    onSuccess: () => {
      toast.success('密码已重置，该用户需重新登录')
      onClose()
    },
    onError: (e) => handleServerError(e, form),
  })
  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={`重置密码：${user.username}`}
      formId='reset-pwd-form'
      submitting={mutation.isPending}
      className='sm:max-w-sm'
    >
      <Form {...form}>
        <form id='reset-pwd-form' onSubmit={form.handleSubmit((v) => mutation.mutate(v.password))} className='grid gap-4'>
          <PasswordField control={form.control} name='password' label='新密码' required />
          <PasswordField control={form.control} name='confirm' label='确认密码' required />
        </form>
      </Form>
    </FormDialog>
  )
}
