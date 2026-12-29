import { useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { permissionApi, tenantApi } from '@/api'
import type { Permission, Status, TenantPackage } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form, FormLabel } from '@/components/ui/form'
import { CheckboxTree } from '@/components/pro/checkbox-tree'
import { FormDialog } from '@/components/pro/dialogs'
import { StatusField, TextareaField, TextField } from '@/components/pro/form-fields'
import { permToCheckNodes } from '@/components/pro/tree-utils'

const schema = z.object({
  name: z.string().min(1, '请输入套餐名称').max(64),
  status: z.number(),
  remark: z.string().max(255),
})
type FormValues = z.infer<typeof schema>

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
  const isEdit = !!pkg
  const [permissionIds, setPermissionIds] = useState<string[]>(pkg?.permissionIds ?? [])

  const { data: perms = [] } = useQuery({
    queryKey: ['assignable-permissions'],
    queryFn: permissionApi.listAssignablePermissions,
  })
  const checkNodes = useMemo(() => permToCheckNodes(stripPlatformOnly(perms)), [perms])

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: pkg?.name ?? '',
      status: pkg?.status ?? 1,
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
      toast.success(isEdit ? '已保存' : '已创建')
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? '编辑套餐' : '新增套餐'}
      formId='package-form'
      submitting={mutation.isPending}
      className='sm:max-w-2xl'
    >
      <Form {...form}>
        <form id='package-form' onSubmit={form.handleSubmit((v) => mutation.mutate(v))} className='grid gap-4'>
          <div className='grid grid-cols-1 gap-4 sm:grid-cols-2'>
            <TextField control={form.control} name='name' label='套餐名称' required />
            <StatusField control={form.control} name='status' />
          </div>
          <TextareaField control={form.control} name='remark' label='备注' />
          <div className='grid gap-2'>
            <FormLabel>包含权限（已自动排除平台专属权限）</FormLabel>
            <CheckboxTree nodes={checkNodes} value={permissionIds} onChange={setPermissionIds} />
          </div>
        </form>
      </Form>
    </FormDialog>
  )
}
