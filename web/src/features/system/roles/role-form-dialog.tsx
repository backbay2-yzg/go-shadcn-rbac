import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { roleApi } from '@/api'
import type { Role, Status } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import { NumberField, StatusField, TextareaField, TextField } from '@/components/pro/form-fields'

const schema = z.object({
  code: z
    .string()
    .min(2, '至少 2 个字符')
    .max(64)
    .regex(/^[a-zA-Z][a-zA-Z0-9_]*$/, '以字母开头，只能包含字母、数字、下划线'),
  name: z.string().min(1, '请输入名称').max(64),
  sort: z.number(),
  status: z.number(),
  remark: z.string().max(255),
})
type FormValues = z.infer<typeof schema>

export function RoleFormDialog({
  role,
  onClose,
  onSaved,
}: {
  role: Role | null
  onClose: () => void
  onSaved: () => void
}) {
  const isEdit = !!role
  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      code: role?.code ?? '',
      name: role?.name ?? '',
      sort: role?.sort ?? 0,
      status: role?.status ?? 1,
      remark: role?.remark ?? '',
    },
  })
  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = { ...v, status: v.status as Status }
      return isEdit ? roleApi.updateRole(role.id, body) : roleApi.createRole(body)
    },
    onSuccess: () => {
      toast.success(isEdit ? '已保存' : '已创建，请为角色分配权限')
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? '编辑角色' : '新增角色'}
      formId='role-form'
      submitting={mutation.isPending}
    >
      <Form {...form}>
        <form id='role-form' onSubmit={form.handleSubmit((v) => mutation.mutate(v))} className='grid grid-cols-2 gap-4'>
          <TextField control={form.control} name='name' label='角色名称' required />
          <TextField
            control={form.control}
            name='code'
            label='角色编码'
            required
            disabled={role?.builtin}
            placeholder='如 auditor'
          />
          <NumberField control={form.control} name='sort' label='排序' />
          <StatusField control={form.control} name='status' />
          <TextareaField control={form.control} name='remark' label='备注' className='col-span-2' />
        </form>
      </Form>
    </FormDialog>
  )
}
