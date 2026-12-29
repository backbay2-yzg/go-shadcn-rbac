import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { deptApi } from '@/api'
import type { Dept, Status } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  NumberField,
  StatusField,
  TextField,
  TreeSelectField,
} from '@/components/pro/form-fields'
import { deptToOptions } from '@/components/pro/tree-utils'

export type DeptFormTarget =
  | { mode: 'create'; parentId: string }
  | { mode: 'edit'; item: Dept }

const schema = z.object({
  parentId: z.string(),
  name: z.string().min(1, '请输入部门名称').max(64),
  sort: z.number(),
  leader: z.string().max(64),
  phone: z.string().max(32),
  email: z.union([z.literal(''), z.email('邮箱格式不正确')]),
  status: z.number(),
})
type FormValues = z.infer<typeof schema>

export function DeptFormDialog({
  target,
  tree,
  onClose,
  onSaved,
}: {
  target: DeptFormTarget
  tree: Dept[]
  onClose: () => void
  onSaved: () => void
}) {
  const isEdit = target.mode === 'edit'
  const item = isEdit ? target.item : undefined

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      parentId: isEdit ? item!.parentId : target.parentId,
      name: item?.name ?? '',
      sort: item?.sort ?? 0,
      leader: item?.leader ?? '',
      phone: item?.phone ?? '',
      email: item?.email ?? '',
      status: item?.status ?? 1,
    },
  })

  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = { ...v, parentId: v.parentId || '0', status: v.status as Status }
      return isEdit ? deptApi.updateDept(item!.id, body) : deptApi.createDept(body)
    },
    onSuccess: () => {
      toast.success(isEdit ? '已保存' : '已创建')
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? '编辑部门' : '新增部门'}
      formId='dept-form'
      submitting={mutation.isPending}
    >
      <Form {...form}>
        <form
          id='dept-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
          className='grid grid-cols-1 gap-4 sm:grid-cols-2'
        >
          <TreeSelectField
            control={form.control}
            name='parentId'
            label='上级部门'
            options={deptToOptions(tree, item?.id)}
            allowRoot='顶级部门'
            className='sm:col-span-2'
          />
          <TextField control={form.control} name='name' label='部门名称' required />
          <TextField control={form.control} name='leader' label='负责人' />
          <TextField control={form.control} name='phone' label='联系电话' />
          <TextField control={form.control} name='email' label='邮箱' />
          <NumberField control={form.control} name='sort' label='排序' />
          <StatusField control={form.control} name='status' />
        </form>
      </Form>
    </FormDialog>
  )
}
