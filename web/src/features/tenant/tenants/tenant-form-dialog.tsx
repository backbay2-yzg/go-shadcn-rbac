import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { tenantApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Status, Tenant } from '@/api/types'
import { endOfDayToUTCISO, toDateInputValue } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  NumberField,
  PasswordField,
  SelectField,
  StatusField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'

interface FormValues {
  code: string
  name: string
  packageId: string
  contactName: string
  contactPhone: string
  status: number
  maxUsers: number
  expireDate: string
  remark: string
  adminUsername: string
  adminPassword: string
}

export function TenantFormDialog({
  tenant,
  onClose,
  onSaved,
}: {
  tenant: Tenant | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = !!tenant
  const isPlatform = !!tenant?.isPlatform
  const { data: packages = [] } = useQuery({
    queryKey: ['tenant-package-options'],
    queryFn: tenantApi.listTenantPackageOptions,
    enabled: !isPlatform,
  })

  const schema = useMemo(
    () =>
      z
        .object({
          code: z.string(),
          name: z.string().min(1, t('validation.requiredTenantName')).max(128),
          packageId: z.string(),
          contactName: z.string().max(64),
          contactPhone: z.string().max(32),
          status: z.number(),
          maxUsers: z.number().int().min(0),
          expireDate: z.string(),
          remark: z.string().max(255),
          adminUsername: z.string(),
          adminPassword: z.string(),
        })
        .superRefine((v, ctx) => {
          if (!isPlatform && !v.packageId) {
            ctx.addIssue({
              code: 'custom',
              path: ['packageId'],
              message: t('validation.selectPackage'),
            })
          }
          if (isEdit) return
          if (!/^[a-z][a-z0-9-]{1,31}$/.test(v.code)) {
            ctx.addIssue({
              code: 'custom',
              path: ['code'],
              message: t('validation.slugPattern'),
            })
          }
          if (v.adminUsername.trim().length < 2) {
            ctx.addIssue({
              code: 'custom',
              path: ['adminUsername'],
              message: t('validation.minAdminUsername'),
            })
          }
          if (v.adminPassword.length < 6) {
            ctx.addIssue({
              code: 'custom',
              path: ['adminPassword'],
              message: t('validation.minAdminPassword'),
            })
          }
        }),
    [isEdit, isPlatform, t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      code: tenant?.code ?? '',
      name: tenant?.name ?? '',
      packageId:
        tenant?.packageId && tenant.packageId !== '0' ? tenant.packageId : '',
      contactName: tenant?.contactName ?? '',
      contactPhone: tenant?.contactPhone ?? '',
      status: tenant?.status ?? 1,
      maxUsers: tenant?.maxUsers ?? 0,
      expireDate: toDateInputValue(tenant?.expireAt),
      remark: tenant?.remark ?? '',
      adminUsername: 'admin',
      adminPassword: '',
    },
  })

  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const expireAt = v.expireDate ? endOfDayToUTCISO(v.expireDate) : null
      const base = {
        name: v.name.trim(),
        packageId: isPlatform ? '0' : v.packageId,
        contactName: v.contactName,
        contactPhone: v.contactPhone,
        status: v.status as Status,
        maxUsers: isPlatform ? 0 : v.maxUsers,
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
      toast.success(isEdit ? t('common.saved') : t('tenant.tenants.createdTip'))
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? t('tenant.tenants.edit') : t('tenant.tenants.create')}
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
            label={t('tenant.tenants.name')}
            required
          />
          <TextField
            control={form.control}
            name='code'
            label={t('tenant.tenants.code')}
            required
            disabled={isEdit}
            placeholder={t('tenant.tenants.codePlaceholder')}
          />
          {!isPlatform && (
            <SelectField
              control={form.control}
              name='packageId'
              label={t('tenant.tenants.packageLabel')}
              required
              options={packages.map((p) => ({ label: p.label, value: p.id }))}
            />
          )}
          {!isPlatform && <StatusField control={form.control} name='status' />}
          {!isEdit && (
            <>
              <TextField
                control={form.control}
                name='adminUsername'
                label={t('tenant.tenants.adminUsername')}
                required
              />
              <PasswordField
                control={form.control}
                name='adminPassword'
                label={t('tenant.tenants.adminPassword')}
                required
              />
            </>
          )}
          <TextField
            control={form.control}
            name='contactName'
            label={t('tenant.tenants.contactName')}
          />
          <TextField
            control={form.control}
            name='contactPhone'
            label={t('tenant.tenants.contactPhone')}
            placeholder={t('profile.phonePlaceholder')}
          />
          {!isPlatform && (
            <>
              <NumberField
                control={form.control}
                name='maxUsers'
                label={t('tenant.tenants.maxUsers')}
                description={t('tenant.tenants.maxUsersDesc')}
              />
              <TextField
                control={form.control}
                name='expireDate'
                label={t('tenant.tenants.expireDate')}
                type='date'
                description={t('tenant.tenants.expireDateDesc')}
              />
            </>
          )}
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
