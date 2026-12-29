import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { deptApi, roleApi, userApi } from '@/api'
import type { Status, User } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  MultiSelectField,
  PasswordField,
  SelectField,
  StatusField,
  TextareaField,
  TextField,
  TreeSelectField,
} from '@/components/pro/form-fields'
import { deptToOptions } from '@/components/pro/tree-utils'

const schema = z.object({
  username: z.string(),
  password: z.string(),
  nickname: z.string().min(1, '请输入昵称').max(64),
  deptId: z.string(),
  roleIds: z.array(z.string()),
  phone: z.string().max(32),
  email: z.union([z.literal(''), z.email('邮箱格式不正确')]),
  gender: z.number(),
  status: z.number(),
  remark: z.string().max(255),
})
type FormValues = z.infer<typeof schema>

const GENDER_OPTIONS = [
  { label: '未知', value: '0' },
  { label: '男', value: '1' },
  { label: '女', value: '2' },
]

interface Props {
  /** null 表示新增 */
  user: User | null
  onClose: () => void
  onSaved: () => void
}

export function UserFormDialog({ user, onClose, onSaved }: Props) {
  const isEdit = !!user
  const { data: depts = [] } = useQuery({ queryKey: ['dept-options'], queryFn: deptApi.listDeptOptions })
  const { data: roles = [] } = useQuery({ queryKey: ['role-options'], queryFn: roleApi.listRoleOptions })

  const form = useForm<FormValues>({
    resolver: zodResolver(
      schema.superRefine((v, ctx) => {
        if (isEdit) return
        if (v.username.trim().length < 2) ctx.addIssue({ code: 'custom', path: ['username'], message: '账号至少 2 个字符' })
        if (v.password.length < 6) ctx.addIssue({ code: 'custom', path: ['password'], message: '密码至少 6 位' })
      })
    ),
    defaultValues: {
      username: user?.username ?? '',
      password: '',
      nickname: user?.nickname ?? '',
      deptId: user?.deptId && user.deptId !== '0' ? user.deptId : '',
      roleIds: user?.roles.map((r) => r.id) ?? [],
      phone: user?.phone ?? '',
      email: user?.email ?? '',
      gender: user?.gender ?? 0,
      status: user?.status ?? 1,
      remark: user?.remark ?? '',
    },
  })

  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = {
        nickname: v.nickname,
        deptId: v.deptId || '0',
        roleIds: v.roleIds,
        phone: v.phone,
        email: v.email,
        gender: v.gender as 0 | 1 | 2,
        status: v.status as Status,
        remark: v.remark,
      }
      return isEdit
        ? userApi.updateUser(user.id, body)
        : userApi.createUser({ ...body, username: v.username.trim(), password: v.password })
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
      title={isEdit ? '编辑用户' : '新增用户'}
      formId='user-form'
      submitting={mutation.isPending}
      className='sm:max-w-2xl'
    >
      <Form {...form}>
        <form
          id='user-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
          className='grid grid-cols-1 gap-4 sm:grid-cols-2'
        >
          <TextField control={form.control} name='username' label='账号' required disabled={isEdit} />
          {!isEdit && <PasswordField control={form.control} name='password' label='初始密码' required />}
          <TextField control={form.control} name='nickname' label='昵称' required />
          <TreeSelectField control={form.control} name='deptId' label='部门' options={deptToOptions(depts)} />
          <MultiSelectField
            control={form.control}
            name='roleIds'
            label='角色'
            options={roles.map((r) => ({ label: r.name, value: r.id }))}
            className='sm:col-span-2'
          />
          <TextField control={form.control} name='phone' label='手机号' />
          <TextField control={form.control} name='email' label='邮箱' />
          <SelectField control={form.control} name='gender' label='性别' options={GENDER_OPTIONS} numeric />
          <StatusField control={form.control} name='status' />
          <TextareaField control={form.control} name='remark' label='备注' className='sm:col-span-2' />
        </form>
      </Form>
    </FormDialog>
  )
}
