import { useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { permissionApi, tenantApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Permission, Status, TenantPackage } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form, FormLabel } from '@/components/ui/form'
import { CheckboxTree } from '@/components/pro/checkbox-tree'
import { FormDialog } from '@/components/pro/dialogs'
import {
  NumberField,
  StatusField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'
import { permToCheckNodes } from '@/components/pro/tree-utils'

interface FormValues {
  name: string
  status: number
  maxUsers: number
  remark: string
}

/** 剔除平台专属权限（套餐不可分配 platformOnly 节点） */
function stripPlatformOnly(nodes: Permission[]): Permission[] {
  return nodes
    .filter((n) => !n.platformOnly)
    .map((n) => ({ ...n, children: stripPlatformOnly(n.children ?? []) }))
}

export function PackageFormDialog({
  pkg,
  onClose,
  onSaved,
}: {
  pkg: TenantPackage | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = !!pkg
  const [permissionIds, setPermissionIds] = useState<string[]>(
    pkg?.permissionIds ?? []
  )

  const { data: perms = [] } = useQuery({
    queryKey: ['assignable-permissions'],
    queryFn: permissionApi.listAssignablePermissions,
  })
  const checkNodes = useMemo(
    () => permToCheckNodes(stripPlatformOnly(perms)),
    [perms]
  )

  const schema = useMemo(
    () =>
      z.object({
        name: z.string().min(1, t('validation.requiredPackageName')).max(64),
        status: z.number(),
        maxUsers: z.number().int().min(0),
        remark: z.string().max(255),
      }),
    [t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: pkg?.name ?? '',
      status: pkg?.status ?? 1,
      maxUsers: pkg?.maxUsers ?? 0,
      remark: pkg?.remark ?? '',
    },
  })

  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = { ...v, status: v.status as Status, permissionIds }
      return isEdit
        ? tenantApi.updateTenantPackage(pkg.id, body)
        : tenantApi.createTenantPackage(body)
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
      title={isEdit ? t('tenant.packages.edit') : t('tenant.packages.create')}
      formId='package-form'
      submitting={mutation.isPending}
      className='sm:max-w-2xl'
    >
      <Form {...form}>
        <form
          id='package-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
          className='grid gap-4'
        >
          <div className='grid grid-cols-1 items-start gap-4 sm:grid-cols-3'>
            <TextField
              control={form.control}
              name='name'
              label={t('tenant.packages.name')}
              required
            />
            <NumberField
              control={form.control}
              name='maxUsers'
              label={t('tenant.packages.maxUsers')}
              description={t('tenant.packages.maxUsersDesc')}
            />
            <StatusField control={form.control} name='status' />
          </div>
          <TextareaField
            control={form.control}
            name='remark'
            label={t('common.remark')}
          />
          <div className='grid gap-2'>
            <FormLabel>{t('tenant.packages.permissionsLabel')}</FormLabel>
            <CheckboxTree
              nodes={checkNodes}
              value={permissionIds}
              onChange={setPermissionIds}
            />
          </div>
        </form>
      </Form>
    </FormDialog>
  )
}
