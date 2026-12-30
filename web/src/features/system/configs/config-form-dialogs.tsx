import { useEffect, useMemo } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { configApi } from '@/api'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { ConfigValueType, SysConfigItem } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  SelectField,
  SwitchField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'

const MAX_CONFIG_VALUE_LENGTH = 16000

interface GlobalFormValues {
  key: string
  name: string
  value: string
  valueType: ConfigValueType
  groupName: string
  overridable: boolean
  publicVisible: boolean
  remark: string
}

const VALUE_TYPE_OPTIONS: { label: string; value: ConfigValueType }[] = [
  { label: 'string', value: 'string' },
  { label: 'int', value: 'int' },
  { label: 'bool', value: 'bool' },
  { label: 'json', value: 'json' },
]

const BOOL_OPTIONS = [
  { label: 'true', value: 'true' },
  { label: 'false', value: 'false' },
]

function validateTypedConfigValue(
  valueType: ConfigValueType,
  raw: string,
  t: TFunction
): string | null {
  if (raw.length > MAX_CONFIG_VALUE_LENGTH) {
    return t('validation.maxChars', { max: MAX_CONFIG_VALUE_LENGTH })
  }
  const trimmed = raw.trim()
  if (valueType === 'bool') {
    if (trimmed !== 'true' && trimmed !== 'false') {
      return t('validation.invalidBool')
    }
  } else if (valueType === 'int') {
    if (!/^-?\d+$/.test(trimmed)) {
      return t('validation.invalidInt')
    }
  } else if (valueType === 'json') {
    if (!trimmed) return t('validation.invalidJson')
    try {
      JSON.parse(trimmed)
    } catch {
      return t('validation.invalidJson')
    }
  }
  return null
}

function normalizeTypedConfigValue(
  valueType: ConfigValueType,
  raw: string
): string {
  if (valueType === 'bool' || valueType === 'int' || valueType === 'json') {
    return raw.trim()
  }
  return raw
}

export function ConfigFormDialog({
  item,
  onClose,
  onSaved,
}: {
  item: SysConfigItem | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = !!item
  const isBuiltin = !!item?.builtin

  const schema = useMemo(
    () =>
      z
        .object({
          key: z
            .string()
            .min(2, t('validation.minChars2'))
            .max(128)
            .regex(/^[a-z][a-zA-Z0-9._-]*$/, t('configs.keyPattern')),
          name: z.string().min(1, t('validation.requiredName')).max(128),
          value: z
            .string()
            .max(
              MAX_CONFIG_VALUE_LENGTH,
              t('validation.maxChars', { max: MAX_CONFIG_VALUE_LENGTH })
            ),
          valueType: z.enum(['string', 'int', 'bool', 'json']),
          groupName: z.string().max(64),
          overridable: z.boolean(),
          publicVisible: z.boolean(),
          remark: z.string().max(255),
        })
        .superRefine((v, ctx) => {
          const err = validateTypedConfigValue(v.valueType, v.value, t)
          if (err) {
            ctx.addIssue({ code: 'custom', path: ['value'], message: err })
          }
        }),
    [t]
  )

  const form = useForm<GlobalFormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      key: item?.key ?? '',
      name: item?.name ?? '',
      value: item?.globalValue ?? '',
      valueType: item?.valueType ?? 'string',
      groupName: item?.groupName ?? 'general',
      overridable: item?.overridable ?? false,
      publicVisible: item?.publicVisible ?? false,
      remark: item?.remark ?? '',
    },
  })

  const curType = useWatch({ control: form.control, name: 'valueType' })

  useEffect(() => {
    if (curType === 'bool') {
      const val = form.getValues('value').trim()
      if (val !== 'true' && val !== 'false') {
        form.setValue('value', 'false')
      }
    }
  }, [curType, form])

  const groupOptions = useMemo(
    () => [
      { label: t('configs.groups.general'), value: 'general' },
      { label: t('configs.groups.security'), value: 'security' },
      { label: t('configs.groups.storage'), value: 'storage' },
      { label: t('configs.groups.audit'), value: 'audit' },
    ],
    [t]
  )

  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: GlobalFormValues) => {
      const body = {
        ...v,
        value: normalizeTypedConfigValue(v.valueType, v.value),
      }
      return isEdit
        ? configApi.updateConfig(item.id, body)
        : configApi.createConfig(body)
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
      title={isEdit ? t('configs.edit') : t('configs.create')}
      formId='sys-config-form'
      submitting={mutation.isPending}
      className='sm:max-w-2xl'
    >
      <Form {...form}>
        <form
          id='sys-config-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
          className='grid grid-cols-1 gap-4 sm:grid-cols-2'
        >
          <TextField
            control={form.control}
            name='key'
            label={t('configs.key')}
            required
            disabled={isBuiltin}
            placeholder={t('configs.keyPlaceholder')}
          />
          <TextField
            control={form.control}
            name='name'
            label={t('configs.name')}
            required
          />
          <SelectField
            control={form.control}
            name='valueType'
            label={t('configs.valueType')}
            required
            options={VALUE_TYPE_OPTIONS.map((o) => ({
              ...o,
              disabled: isBuiltin && o.value !== item?.valueType,
            }))}
          />
          <SelectField
            control={form.control}
            name='groupName'
            label={t('configs.group')}
            options={groupOptions}
          />
          {curType === 'bool' ? (
            <SelectField
              control={form.control}
              name='value'
              label={t('configs.value')}
              options={BOOL_OPTIONS}
              className='sm:col-span-2'
            />
          ) : curType === 'json' ? (
            <TextareaField
              control={form.control}
              name='value'
              label={t('configs.value')}
              className='sm:col-span-2'
            />
          ) : (
            <TextField
              control={form.control}
              name='value'
              label={t('configs.value')}
              className='sm:col-span-2'
            />
          )}
          <SwitchField
            control={form.control}
            name='overridable'
            label={t('configs.overridable')}
            description={t('configs.overridableDesc')}
          />
          <SwitchField
            control={form.control}
            name='publicVisible'
            label={t('configs.publicVisible')}
            description={t('configs.publicVisibleDesc')}
          />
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

export function ConfigOverrideDialog({
  item,
  onClose,
  onSaved,
}: {
  item: SysConfigItem
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()

  const schema = useMemo(
    () =>
      z
        .object({
          value: z
            .string()
            .max(
              MAX_CONFIG_VALUE_LENGTH,
              t('validation.maxChars', { max: MAX_CONFIG_VALUE_LENGTH })
            ),
        })
        .superRefine((v, ctx) => {
          const err = validateTypedConfigValue(item.valueType, v.value, t)
          if (err) {
            ctx.addIssue({ code: 'custom', path: ['value'], message: err })
          }
        }),
    [item.valueType, t]
  )

  const form = useForm<{ value: string }>({
    resolver: zodResolver(schema),
    defaultValues: { value: item.overrideValue ?? item.globalValue },
  })

  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: { value: string }) =>
      configApi.setTenantConfigOverride(item.id, {
        value: normalizeTypedConfigValue(item.valueType, v.value),
      }),
    onSuccess: () => {
      toast.success(t('common.saved'))
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t('configs.overrideTitle', { name: item.name })}
      description={`${item.key} (${item.valueType}) · ${t('configs.globalValue')}: ${item.globalValue || '-'}`}
      formId='tenant-config-override-form'
      submitting={mutation.isPending}
    >
      <Form {...form}>
        <form
          id='tenant-config-override-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
          className='grid gap-4'
        >
          {item.valueType === 'bool' ? (
            <SelectField
              control={form.control}
              name='value'
              label={t('configs.value')}
              options={BOOL_OPTIONS}
            />
          ) : item.valueType === 'json' ? (
            <TextareaField
              control={form.control}
              name='value'
              label={t('configs.value')}
            />
          ) : (
            <TextField
              control={form.control}
              name='value'
              label={t('configs.value')}
            />
          )}
        </form>
      </Form>
    </FormDialog>
  )
}
