import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { deptApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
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
  { mode: 'create'; parentId: string } | { mode: 'edit'; item: Dept }

interface FormValues {
  parentId: string
  name: string
  sort: number
  leader: string
  phone: string
  email: string
  status: number
}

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
  const { t } = useTranslation()
  const isEdit = target.mode === 'edit'
  const item = isEdit ? target.item : undefined

  const schema = useMemo(
    () =>
      z.object({
        parentId: z.string(),
        name: z.string().min(1, t('validation.requiredDeptName')).max(64),
        sort: z.number(),
        leader: z.string().max(64),
        phone: z.string().max(32),
        email: z.union([z.literal(''), z.email(t('validation.invalidEmail'))]),
        status: z.number(),
      }),
    [t]
  )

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
      const body = {
        ...v,
        parentId: v.parentId || '0',
        status: v.status as Status,
      }
      return isEdit
        ? deptApi.updateDept(item!.id, body)
        : deptApi.createDept(body)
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
      title={isEdit ? t('depts.edit') : t('depts.create')}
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
            label={t('depts.parent')}
            options={deptToOptions(tree, item?.id)}
            allowRoot={t('depts.rootOption')}
            className='sm:col-span-2'
          />
          <TextField
            control={form.control}
            name='name'
            label={t('depts.name')}
            required
          />
          <TextField
            control={form.control}
            name='leader'
            label={t('depts.leader')}
          />
          <TextField
            control={form.control}
            name='phone'
            label={t('depts.phone')}
            placeholder={t('profile.phonePlaceholder')}
          />
          <TextField
            control={form.control}
            name='email'
            label={t('depts.email')}
          />
          <NumberField
            control={form.control}
            name='sort'
            label={t('common.sort')}
          />
          <StatusField control={form.control} name='status' />
        </form>
      </Form>
    </FormDialog>
  )
}
