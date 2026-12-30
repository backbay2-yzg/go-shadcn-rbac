import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { dictApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { DictData, DictType, Status } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  NumberField,
  SelectField,
  StatusField,
  SwitchField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'

interface TypeFormValues {
  code: string
  name: string
  status: number
  overridable: boolean
  remark: string
}

export function DictTypeFormDialog({
  item,
  onClose,
  onSaved,
}: {
  item: DictType | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isPlatform = useAuthStore((s) => !!s.me?.tenant.isPlatform)
  const isEdit = !!item
  const lockCode = !!(item?.builtin || item?.overridden)

  const typeSchema = useMemo(
    () =>
      z.object({
        code: z
          .string()
          .min(2, t('validation.minChars2'))
          .max(64)
          .regex(/^[a-z][a-z0-9_]*$/, t('validation.lowerCodePattern')),
        name: z.string().min(1, t('validation.requiredName')).max(64),
        status: z.number(),
        overridable: z.boolean(),
        remark: z.string().max(255),
      }),
    [t]
  )

  const form = useForm<TypeFormValues>({
    resolver: zodResolver(typeSchema),
    defaultValues: {
      code: item?.code ?? '',
      name: item?.name ?? '',
      status: item?.status ?? 1,
      overridable: item?.overridable ?? false,
      remark: item?.remark ?? '',
    },
  })
  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: TypeFormValues) => {
      const body = {
        code: v.code,
        name: v.name,
        status: v.status as Status,
        ...(isPlatform
          ? { overridable: item?.builtin ? false : v.overridable }
          : {}),
        remark: v.remark,
      }
      return isEdit
        ? dictApi.updateDictType(item.id, body)
        : dictApi.createDictType(body)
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
      title={isEdit ? t('dicts.editType') : t('dicts.createTypeTitle')}
      formId='dict-type-form'
      submitting={mutation.isPending}
    >
      <Form {...form}>
        <form
          id='dict-type-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
          className='grid gap-4'
        >
          <TextField
            control={form.control}
            name='name'
            label={t('dicts.name')}
            required
          />
          <TextField
            control={form.control}
            name='code'
            label={t('dicts.code')}
            required
            disabled={lockCode}
            placeholder={t('dicts.codePlaceholder')}
          />
          <StatusField control={form.control} name='status' />
          {isPlatform && !item?.builtin && (
            <SwitchField
              control={form.control}
              name='overridable'
              label={t('dicts.overridable')}
              description={t('dicts.overridableDesc')}
            />
          )}
          <TextareaField
            control={form.control}
            name='remark'
            label={t('common.remark')}
          />
        </form>
      </Form>
    </FormDialog>
  )
}

interface DataFormValues {
  label: string
  i18nKey: string
  value: string
  tagType: string
  sort: number
  status: number
  remark: string
}

export function DictDataFormDialog({
  typeCode,
  item,
  onClose,
  onSaved,
}: {
  typeCode: string
  item: DictData | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = !!item

  const tagOptions = useMemo(
    () => [
      { label: t('dicts.tagPlain'), value: '__none__' },
      { label: t('dicts.tagDefault'), value: 'default' },
      { label: t('dicts.tagSecondary'), value: 'secondary' },
      { label: t('dicts.tagDestructive'), value: 'destructive' },
      { label: t('dicts.tagOutline'), value: 'outline' },
    ],
    [t]
  )

  const dataSchema = useMemo(
    () =>
      z.object({
        label: z.string().min(1, t('validation.requiredLabel')).max(64),
        i18nKey: z.string().max(128),
        value: z.string().min(1, t('validation.requiredValue')).max(64),
        tagType: z.string(),
        sort: z.number(),
        status: z.number(),
        remark: z.string().max(255),
      }),
    [t]
  )

  const form = useForm<DataFormValues>({
    resolver: zodResolver(dataSchema),
    defaultValues: {
      label: item?.label ?? '',
      i18nKey: item?.i18nKey ?? '',
      value: item?.value ?? '',
      tagType: item?.tagType || '__none__',
      sort: item?.sort ?? 0,
      status: item?.status ?? 1,
      remark: item?.remark ?? '',
    },
  })
  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: DataFormValues) => {
      const body = {
        typeCode,
        label: v.label,
        i18nKey: v.i18nKey.trim(),
        value: v.value,
        tagType: v.tagType === '__none__' ? '' : v.tagType,
        sort: v.sort,
        status: v.status as Status,
        remark: v.remark,
      }
      return isEdit
        ? dictApi.updateDictData(item.id, body)
        : dictApi.createDictData(body)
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
      title={isEdit ? t('dicts.editData') : t('dicts.createData')}
      formId='dict-data-form'
      submitting={mutation.isPending}
    >
      <Form {...form}>
        <form
          id='dict-data-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
          className='grid grid-cols-2 gap-4'
        >
          <TextField
            control={form.control}
            name='label'
            label={t('dicts.label')}
            required
          />
          <TextField
            control={form.control}
            name='value'
            label={t('dicts.value')}
            required
          />
          <TextField
            control={form.control}
            name='i18nKey'
            label={t('dicts.i18nKey')}
            placeholder={t('dicts.i18nKeyPlaceholder')}
            className='col-span-2'
          />
          <SelectField
            control={form.control}
            name='tagType'
            label={t('dicts.tagType')}
            options={tagOptions}
          />
          <NumberField
            control={form.control}
            name='sort'
            label={t('common.sort')}
          />
          <StatusField
            control={form.control}
            name='status'
            className='col-span-2'
          />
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
