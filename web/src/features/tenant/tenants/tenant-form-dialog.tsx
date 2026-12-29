import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { tenantApi } from '@/api'
import type { Status, Tenant } from '@/api/types'
import { formatDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  PasswordField,
  SelectField,
  StatusField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'

const schema = z.object({
  code: z.string(),
  name: z.string().min(1, '请输入租户名称').max(128),
  packageId: z.string(),
  contactName: z.string().max(64),
  contactPhone: z.string().max(32),
  status: z.number(),
  expireDate: z.string(),
  remark: z.string().max(255),
  adminUsername: z.string(),
  adminPassword: z.string(),
})
type FormValues = z.infer<typeof schema>

export function TenantFormDialog({
  tenant,
  onClose,
  onSaved,
}: {
  tenant: Tenant | null
  onClose: () => void
  onSaved: () => void
}) {
  const isEdit = !!tenant
  const isPlatform = !!tenant?.isPlatform
  const { data: packages = [] } = useQuery({
    queryKey: ['tenant-package-options'],
    queryFn: tenantApi.listTenantPackageOptions,
    enabled: !isPlatform,
  })

  const form = useForm<FormValues>({
    resolver: zodResolver(
      schema.superRefine((v, ctx) => {
        if (!isPlatform && !v.packageId) {
          ctx.addIssue({ code: 'custom', path: ['packageId'], message: '请选择租户套餐' })
        }
        if (isEdit) return
        if (!/^[a-z][a-z0-9-]{1,31}$/.test(v.code)) {
          ctx.addIssue({
            code: 'custom',
            path: ['code'],
            message: '2-32 位，以小写字母开头，仅含小写字母、数字、中划线',
          })
        }
        if (v.adminUsername.trim().length < 2) {
          ctx.addIssue({ code: 'custom', path: ['adminUsername'], message: '管理员账号至少 2 位' })
        }
        if (v.adminPassword.length < 6) {
          ctx.addIssue({ code: 'custom', path: ['adminPassword'], message: '管理员密码至少 6 位' })
        }
      })
    ),
    defaultValues: {
      code: tenant?.code ?? '',
      name: tenant?.name ?? '',
      packageId: tenant?.packageId && tenant.packageId !== '0' ? tenant.packageId : '',
      contactName: tenant?.contactName ?? '',
      contactPhone: tenant?.contactPhone ?? '',
      status: tenant?.status ?? 1,
      expireDate: tenant?.expireAt ? formatDate(tenant.expireAt) : '',
      remark: tenant?.remark ?? '',
      adminUsername: 'admin',
      adminPassword: '',
    },
  })

  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const expireAt = v.expireDate ? `${v.expireDate}T23:59:59Z` : null
      const base = {
        name: v.name.trim(),
        packageId: isPlatform ? '0' : v.packageId,
        contactName: v.contactName,
        contactPhone: v.contactPhone,
        status: v.status as Status,
        expireAt: isPlatform ? null : expireAt,
        remark: v.remark,
      }
      return isEdit
        ? tenantApi.updateTenant(tenant.id, base)
        : tenantApi.createTenant({
            ...base,
            code: v.code.trim(),
            adminUsername: v.adminUsername.trim(),
            adminPassword: v.adminPassword,
          })
    },
    onSuccess: () => {
      toast.success(isEdit ? '已保存' : '已创建，已自动初始化租户管理员与根部门')
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? '编辑租户' : '新增租户'}
      formId='tenant-form'
      submitting={mutation.isPending}
      className='sm:max-w-2xl'
    >
      <Form {...form}>
        <form
          id='tenant-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
          className='grid grid-cols-1 gap-4 sm:grid-cols-2'
        >
          <TextField
            control={form.control}
            name='name'
            label='租户名称'
            required
          />
          <TextField
            control={form.control}
            name='code'
            label='租户编码'
            required
            disabled={isEdit}
            placeholder='同时作为子域名，如 acme'
          />
          {!isPlatform && (
            <SelectField
              control={form.control}
              name='packageId'
              label='所属套餐'
              required
              options={packages.map((p) => ({ label: p.label, value: p.id }))}
            />
          )}
          {!isPlatform && <StatusField control={form.control} name='status' />}
          {!isEdit && (
            <>
              <TextField control={form.control} name='adminUsername' label='初始管理员账号' required />
              <PasswordField control={form.control} name='adminPassword' label='初始管理员密码' required />
            </>
          )}
          <TextField control={form.control} name='contactName' label='联系人' />
          <TextField control={form.control} name='contactPhone' label='联系电话' />
          {!isPlatform && (
            <TextField
              control={form.control}
              name='expireDate'
              label='过期日期'
              type='date'
              description='留空表示永久有效'
            />
          )}
          <TextareaField control={form.control} name='remark' label='备注' className='sm:col-span-2' />
        </form>
      </Form>
    </FormDialog>
  )
}
