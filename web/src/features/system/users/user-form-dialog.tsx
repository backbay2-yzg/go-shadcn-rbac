import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { deptApi, postApi, roleApi, userApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Status, User, UserUpdate } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { handleServerError } from '@/lib/handle-server-error'
import { usePermission } from '@/hooks/use-permission'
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

interface FormValues {
  username: string
  password: string
  nickname: string
  deptId: string
  roleIds: string[]
  postIds: string[]
  phone: string
  email: string
  gender: number
  locale: string
  status: number
  remark: string
}

interface Props {
  /** null 表示新增 */
  user: User | null
  onClose: () => void
  onSaved: () => void
}

export function UserFormDialog({ user, onClose, onSaved }: Props) {
  const { t } = useTranslation()
  const can = usePermission()
  const me = useAuthStore((s) => s.me)
  const isEdit = !!user
  const canEditSensitive =
    !isEdit || can('system:user:viewSensitive') || user.id === me?.user.id

  const { data: depts = [] } = useQuery({
    queryKey: ['dept-options'],
    queryFn: deptApi.listDeptOptions,
  })
  const { data: roles = [] } = useQuery({
    queryKey: ['role-options'],
    queryFn: roleApi.listRoleOptions,
  })
  const { data: posts = [] } = useQuery({
    queryKey: ['post-options'],
    queryFn: postApi.listPostOptions,
  })

  const schema = useMemo(
    () =>
      z
        .object({
          username: z.string(),
          password: z.string(),
          nickname: z.string().min(1, t('validation.requiredNickname')).max(64),
          deptId: z.string(),
          roleIds: z.array(z.string()),
          postIds: z.array(z.string()),
          phone: z.string().max(32),
          email: canEditSensitive
            ? z.union([z.literal(''), z.email(t('validation.invalidEmail'))])
            : z.string(),
          gender: z.number(),
          locale: z.string(),
          status: z.number(),
          remark: z.string().max(255),
        })
        .superRefine((v, ctx) => {
          if (isEdit) return
          if (v.username.trim().length < 2) {
            ctx.addIssue({
              code: 'custom',
              path: ['username'],
              message: t('validation.minUsername'),
            })
          }
          if (v.password.length < 6) {
            ctx.addIssue({
              code: 'custom',
              path: ['password'],
              message: t('validation.minPassword'),
            })
          }
        }),
    [isEdit, canEditSensitive, t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      username: user?.username ?? '',
      password: '',
      nickname: user?.nickname ?? '',
      deptId: user?.deptId && user.deptId !== '0' ? user.deptId : '',
      roleIds: user?.roles.map((r) => r.id) ?? [],
      postIds: user?.posts?.map((p) => p.id) ?? [],
      phone: user?.phone ?? '',
      email: user?.email ?? '',
      gender: user?.gender ?? 0,
      locale: user?.locale || '__default__',
      status: user?.status ?? 1,
      remark: user?.remark ?? '',
    },
  })

  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const locale =
        v.locale === '__default__' ? '' : (v.locale as '' | 'zh-CN' | 'en-US')
      const base: UserUpdate = {
        nickname: v.nickname,
        deptId: v.deptId || '0',
        roleIds: v.roleIds,
        postIds: v.postIds,
        gender: v.gender as 0 | 1 | 2,
        locale,
        status: v.status as Status,
        remark: v.remark,
        ...(canEditSensitive ? { phone: v.phone, email: v.email } : {}),
      }
      return isEdit
        ? userApi.updateUser(user.id, base)
        : userApi.createUser({
            ...base,
            phone: v.phone,
            email: v.email,
            username: v.username.trim(),
            password: v.password,
          })
    },
    onSuccess: () => {
      toast.success(isEdit ? t('common.saved') : t('common.created'))
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? t('users.edit') : t('users.create')}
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
          <TextField
            control={form.control}
            name='username'
            label={t('users.username')}
            required
            disabled={isEdit}
          />
          {!isEdit && (
            <PasswordField
              control={form.control}
              name='password'
              label={t('users.initialPassword')}
              required
            />
          )}
          <TextField
            control={form.control}
            name='nickname'
            label={t('users.nickname')}
            required
          />
          <TreeSelectField
            control={form.control}
            name='deptId'
            label={t('users.dept')}
            options={deptToOptions(depts)}
            allowRoot={t('common.none')}
          />
          <MultiSelectField
            control={form.control}
            name='roleIds'
            label={t('users.roles')}
            options={roles.map((r) => ({ label: r.name, value: r.id }))}
            className='sm:col-span-2'
          />
          <MultiSelectField
            control={form.control}
            name='postIds'
            label={t('users.posts')}
            options={posts.map((p) => ({ label: p.name, value: p.id }))}
            className='sm:col-span-2'
          />
          <TextField
            control={form.control}
            name='phone'
            label={t('users.phone')}
            placeholder={t('profile.phonePlaceholder')}
            disabled={!canEditSensitive}
            description={
              !canEditSensitive ? t('users.sensitiveReadonlyHint') : undefined
            }
          />
          <TextField
            control={form.control}
            name='email'
            label={t('users.email')}
            disabled={!canEditSensitive}
            description={
              !canEditSensitive ? t('users.sensitiveReadonlyHint') : undefined
            }
          />
          <SelectField
            control={form.control}
            name='gender'
            label={t('users.gender')}
            options={[
              { label: t('dict.sys_user_gender.0'), value: '0' },
              { label: t('dict.sys_user_gender.1'), value: '1' },
              { label: t('dict.sys_user_gender.2'), value: '2' },
            ]}
            numeric
          />
          <SelectField
            control={form.control}
            name='locale'
            label={t('users.locale')}
            options={[
              { label: t('common.followDefault'), value: '__default__' },
              { label: t('common.zhCN'), value: 'zh-CN' },
              { label: t('common.enUS'), value: 'en-US' },
            ]}
          />
          <StatusField control={form.control} name='status' />
          <TextareaField
            control={form.control}
            name='remark'
            label={t('common.remark')}
            className='sm:col-span-2'
          />
        </form>
      </Form>
    </FormDialog>
  )
}
