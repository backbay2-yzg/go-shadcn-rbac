import { useMemo } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { fileApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { StorageConfig, StorageConfigSave } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  PasswordField,
  SelectField,
  StatusField,
  SwitchField,
  TextField,
  TextareaField,
} from '@/components/pro/form-fields'

interface StorageFormValues {
  name: string
  driver: 'local' | 's3'
  isDefault: boolean
  basePath: string
  endpoint: string
  region: string
  bucket: string
  keyPrefix: string
  accessKeyId: string
  secretAccessKey: string
  forcePathStyle: boolean
  status: number
  remark: string
}

export function StorageFormDialog({
  item,
  onClose,
  onSaved,
}: {
  item: StorageConfig | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isPlatform = useAuthStore((s) => !!s.me?.tenant.isPlatform)
  const isEdit = !!item

  const schema = useMemo(
    () =>
      z.object({
        name: z.string().min(1, t('validation.requiredName')).max(64),
        driver: z.enum(['local', 's3']),
        isDefault: z.boolean(),
        basePath: z.string().max(255),
        endpoint: z.string().max(255),
        region: z.string().max(64),
        bucket: z.string().max(128),
        keyPrefix: z.string().max(128),
        accessKeyId: z.string().max(128),
        secretAccessKey: z.string().max(256),
        forcePathStyle: z.boolean(),
        status: z.number(),
        remark: z.string().max(255),
      }),
    [t]
  )

  const form = useForm<StorageFormValues>({
    resolver: zodResolver(schema),
    defaultValues: item
      ? {
          name: item.name,
          driver: isPlatform ? item.driver : 's3',
          isDefault: item.isDefault,
          basePath: item.basePath || './uploads',
          endpoint: item.endpoint,
          region: item.region || 'us-east-1',
          bucket: item.bucket,
          keyPrefix: item.keyPrefix || '',
          accessKeyId: item.accessKeyId,
          secretAccessKey: '',
          forcePathStyle: item.forcePathStyle,
          status: item.status,
          remark: item.remark,
        }
      : {
          name: '',
          driver: 's3',
          isDefault: false,
          basePath: './uploads',
          endpoint: '',
          region: 'us-east-1',
          bucket: '',
          keyPrefix: '',
          accessKeyId: '',
          secretAccessKey: '',
          forcePathStyle: true,
          status: 1,
          remark: '',
        },
  })

  const driver = useWatch({ control: form.control, name: 'driver' })

  const mut = useMutation({
    meta: { silent: true },
    mutationFn: (v: StorageFormValues) => {
      const body: StorageConfigSave = {
        name: v.name.trim(),
        driver: isPlatform ? v.driver : 's3',
        isDefault: v.isDefault,
        basePath: v.basePath.trim(),
        endpoint: v.endpoint.trim(),
        region: v.region.trim(),
        bucket: v.bucket.trim(),
        keyPrefix: v.keyPrefix.trim(),
        accessKeyId: v.accessKeyId.trim(),
        secretAccessKey: v.secretAccessKey,
        forcePathStyle: v.forcePathStyle,
        status: v.status as 1 | 2,
        remark: v.remark.trim(),
      }
      return isEdit
        ? fileApi.updateStorageConfig(item.id, body)
        : fileApi.createStorageConfig(body)
    },
    onSuccess: () => {
      toast.success(isEdit ? t('common.saved') : t('common.created'))
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  const driverOptions = useMemo(
    () =>
      isPlatform
        ? [
            { label: t('storages.drivers.local'), value: 'local' },
            { label: t('storages.drivers.s3'), value: 's3' },
          ]
        : [{ label: t('storages.drivers.s3'), value: 's3' }],
    [isPlatform, t]
  )

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? t('storages.editTitle') : t('storages.createTitle')}
      formId='storage-config-form'
      submitting={mut.isPending}
      className='sm:max-w-2xl'
    >
      <Form {...form}>
        <form
          id='storage-config-form'
          onSubmit={form.handleSubmit((v) => mut.mutate(v))}
          className='grid gap-3'
        >
          <div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
            <TextField
              control={form.control}
              name='name'
              label={t('storages.name')}
              required
            />
            <SelectField
              control={form.control}
              name='driver'
              label={t('storages.driver')}
              disabled={!isPlatform}
              options={driverOptions}
            />
          </div>

          {driver === 'local' && isPlatform ? (
            <TextField
              control={form.control}
              name='basePath'
              label={t('storages.basePath')}
              placeholder='./uploads'
            />
          ) : (
            <>
              <TextField
                control={form.control}
                name='endpoint'
                label={t('storages.endpoint')}
                placeholder='https://s3.amazonaws.com'
                required
              />
              <div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
                <TextField
                  control={form.control}
                  name='region'
                  label={t('storages.region')}
                  placeholder='us-east-1'
                />
                <TextField
                  control={form.control}
                  name='bucket'
                  label={t('storages.bucket')}
                  required
                />
              </div>
              <TextField
                control={form.control}
                name='keyPrefix'
                label={t('storages.keyPrefix')}
                placeholder={t('storages.keyPrefixPlaceholder')}
                description={t('storages.keyPrefixDesc')}
              />
              <TextField
                control={form.control}
                name='accessKeyId'
                label={t('storages.accessKeyId')}
                required
              />
              <PasswordField
                control={form.control}
                name='secretAccessKey'
                label={t('storages.secretAccessKey')}
                placeholder={
                  isEdit && item?.hasSecret
                    ? t('storages.secretKeepPlaceholder')
                    : ''
                }
                required={!isEdit || !item?.hasSecret}
              />
              <SwitchField
                control={form.control}
                name='forcePathStyle'
                label={t('storages.forcePathStyle')}
                description={t('storages.forcePathStyleDesc')}
              />
            </>
          )}

          <div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
            <StatusField control={form.control} name='status' />
            <SwitchField
              control={form.control}
              name='isDefault'
              label={t('storages.isDefault')}
            />
          </div>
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
