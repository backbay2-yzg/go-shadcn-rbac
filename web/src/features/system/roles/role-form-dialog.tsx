import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { roleApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Role, Status } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { useFeature } from '@/hooks/use-public-config'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  NumberField,
  StatusField,
  SwitchField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'

interface FormValues {
  code: string
  name: string
  sort: number
  status: number
  requireMfa: boolean
  remark: string
}

export function RoleFormDialog({
  role,
  onClose,
  onSaved,
}: {
  role: Role | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = !!role
  const mfaEnabled = useFeature('mfa')

  const schema = useMemo(
    () =>
      z.object({
        code: z
          .string()
          .min(2, t('validation.minChars2'))
          .max(64)
          .regex(/^[a-zA-Z][a-zA-Z0-9_]*$/, t('validation.codePattern')),
        name: z.string().min(1, t('validation.requiredName')).max(64),
        sort: z.number(),
        status: z.number(),
        requireMfa: z.boolean(),
        remark: z.string().max(255),
      }),
    [t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      code: role?.code ?? '',
      name: role?.name ?? '',
      sort: role?.sort ?? 0,
      status: role?.status ?? 1,
      requireMfa: role?.requireMfa ?? false,
      remark: role?.remark ?? '',
    },
  })
  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = { ...v, status: v.status as Status }
      return isEdit
        ? roleApi.updateRole(role.id, body)
        : roleApi.createRole(body)
    },
    onSuccess: () => {
      toast.success(isEdit ? t('common.saved') : t('roles.createdTip'))
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? t('roles.edit') : t('roles.create')}
      formId='role-form'
      submitting={mutation.isPending}
    >
      <Form {...form}>
        <form
          id='role-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
          className='grid grid-cols-2 gap-4'
        >
          <TextField
            control={form.control}
            name='name'
            label={t('roles.name')}
            required
          />
          <TextField
            control={form.control}
            name='code'
            label={t('roles.code')}
            required
            disabled={role?.builtin}
            placeholder={t('roles.codePlaceholder')}
          />
          <NumberField
            control={form.control}
            name='sort'
            label={t('common.sort')}
          />
          <StatusField control={form.control} name='status' />
          {mfaEnabled && (
            <SwitchField
              control={form.control}
              name='requireMfa'
              label={t('mfa.requireMfaRole')}
              className='col-span-2'
            />
          )}
          <TextareaField
            control={form.control}
            name='remark'
            label={t('common.remark')}
            className='col-span-2'
          />
        </form>
      </Form>
    </FormDialog>
  )
}
