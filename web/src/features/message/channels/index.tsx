import { useEffect, useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { notifyApi } from '@/api'
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type {
  NotifyChannel,
  NotifyChannelType,
  NotifyDriver,
  Status,
} from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { formatDateTime } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton, FormDialog } from '@/components/pro/dialogs'
import {
  NumberField,
  PasswordField,
  SelectField,
  StatusField,
  SwitchField,
  TextField,
} from '@/components/pro/form-fields'
import { PageHeader } from '@/components/pro/page-header'

const QUERY_KEY = 'notify-channels'

interface ChannelFormValues {
  code: string
  name: string
  channelType: NotifyChannelType
  driver: NotifyDriver
  host: string
  port: number
  username: string
  password: string
  from: string
  accountSid: string
  authToken: string
  endpoint: string
  signName: string
  isDefault: boolean
  status: number
  remark: string
}

function ChannelFormDialog({
  item,
  onClose,
  onSaved,
}: {
  item: NotifyChannel | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = !!item
  const schema = useMemo(
    () =>
      z.object({
        code: z
          .string()
          .min(2, t('validation.minChars2'))
          .max(64)
          .regex(/^[a-z][a-z0-9_]*$/, t('validation.lowerCodePattern')),
        name: z.string().min(1, t('validation.requiredName')).max(128),
        channelType: z.enum(['email', 'sms']),
        driver: z.enum(['console', 'smtp', 'twilio', 'aliyun', 'tencent']),
        host: z.string().max(255),
        port: z.number().int(),
        username: z.string().max(128),
        password: z.string().max(255),
        from: z.string().max(128),
        accountSid: z.string().max(128),
        authToken: z.string().max(255),
        endpoint: z.string().max(255),
        signName: z.string().max(64),
        isDefault: z.boolean(),
        status: z.number(),
        remark: z.string().max(255),
      }),
    [t]
  )

  const form = useForm<ChannelFormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      code: item?.code ?? '',
      name: item?.name ?? '',
      channelType: item?.channelType ?? 'email',
      driver: item?.driver ?? 'console',
      host: item?.host ?? '',
      port: item && item.port > 0 ? item.port : 587,
      username: item?.username ?? '',
      password: '',
      from: item?.from ?? '',
      accountSid: item?.accountSid ?? '',
      authToken: '',
      endpoint: item?.endpoint ?? '',
      signName: item?.signName ?? '',
      isDefault: item?.isDefault ?? false,
      status: item?.status ?? 1,
      remark: item?.remark ?? '',
    },
  })

  const channelType = useWatch({ control: form.control, name: 'channelType' })
  const driver = useWatch({ control: form.control, name: 'driver' })

  const driverOptions = useMemo(() => {
    const emailDrivers: NotifyDriver[] = ['console', 'smtp']
    const smsDrivers: NotifyDriver[] = [
      'console',
      'twilio',
      'aliyun',
      'tencent',
    ]
    const allowed = channelType === 'sms' ? smsDrivers : emailDrivers
    return allowed.map((d) => ({
      label: t(`notify.channels.drivers.${d}`),
      value: d,
    }))
  }, [channelType, t])

  useEffect(() => {
    if (!driverOptions.some((o) => o.value === driver)) {
      form.setValue('driver', 'console')
    }
  }, [driverOptions, driver, form])

  const mut = useMutation({
    meta: { silent: true },
    mutationFn: (v: ChannelFormValues) => {
      const body = { ...v, status: v.status as Status }
      return isEdit
        ? notifyApi.updateNotifyChannel(item.id, body)
        : notifyApi.createNotifyChannel(body)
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
      title={isEdit ? t('notify.channels.edit') : t('notify.channels.create')}
      formId='notify-channel-form'
      submitting={mut.isPending}
      className='sm:max-w-2xl'
    >
      <Form {...form}>
        <form
          id='notify-channel-form'
          onSubmit={form.handleSubmit((v) => mut.mutate(v))}
          className='grid grid-cols-1 gap-4 sm:grid-cols-2'
        >
          <TextField
            control={form.control}
            name='code'
            label={t('notify.channels.code')}
            required
          />
          <TextField
            control={form.control}
            name='name'
            label={t('notify.channels.name')}
            required
          />
          <SelectField
            control={form.control}
            name='channelType'
            label={t('notify.channelType')}
            options={[
              { label: t('notify.types.email'), value: 'email' },
              { label: t('notify.types.sms'), value: 'sms' },
            ]}
          />
          <SelectField
            control={form.control}
            name='driver'
            label={t('notify.channels.driver')}
            options={driverOptions}
          />
          {driver === 'smtp' && (
            <>
              <TextField
                control={form.control}
                name='host'
                label={t('notify.channels.fields.smtpHost')}
                required
              />
              <NumberField
                control={form.control}
                name='port'
                label={t('notify.channels.fields.smtpPort')}
                required
              />
              <TextField
                control={form.control}
                name='username'
                label={t('notify.channels.fields.username')}
              />
              <PasswordField
                control={form.control}
                name='password'
                label={t('notify.channels.fields.password')}
                placeholder={
                  isEdit && item?.hasSecret
                    ? t('storages.secretKeepPlaceholder')
                    : undefined
                }
              />
              <TextField
                control={form.control}
                name='from'
                label={t('notify.channels.fields.fromAddress')}
                className='sm:col-span-2'
                required
              />
            </>
          )}
          {driver === 'twilio' && (
            <>
              <TextField
                control={form.control}
                name='accountSid'
                label={t('notify.channels.fields.accountSid')}
                required
              />
              <PasswordField
                control={form.control}
                name='authToken'
                label={t('notify.channels.fields.authToken')}
                placeholder={
                  isEdit && item?.hasSecret
                    ? t('storages.secretKeepPlaceholder')
                    : undefined
                }
              />
              <TextField
                control={form.control}
                name='from'
                label={t('notify.channels.fields.fromNumber')}
                required
              />
              <TextField
                control={form.control}
                name='endpoint'
                label={t('notify.channels.fields.customEndpoint')}
              />
            </>
          )}
          {(driver === 'aliyun' || driver === 'tencent') && (
            <>
              <TextField
                control={form.control}
                name='endpoint'
                label={t('notify.channels.fields.gatewayEndpoint')}
                required
                className='sm:col-span-2'
              />
              <TextField
                control={form.control}
                name='signName'
                label={t('notify.channels.fields.signName')}
              />
              <PasswordField
                control={form.control}
                name='authToken'
                label={t('notify.channels.fields.hmacSecret')}
                placeholder={
                  isEdit && item?.hasSecret
                    ? t('storages.secretKeepPlaceholder')
                    : undefined
                }
              />
            </>
          )}
          <StatusField control={form.control} name='status' />
          <SwitchField
            control={form.control}
            name='isDefault'
            label={t('storages.isDefault')}
          />
          <TextField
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

export function NotifyChannelsPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const isPlatform = useAuthStore((s) => !!s.me?.tenant.isPlatform)
  const [editing, setEditing] = useState<NotifyChannel | null | undefined>(
    undefined
  )

  const { data = [], isFetching } = useQuery({
    queryKey: [QUERY_KEY],
    queryFn: notifyApi.listNotifyChannels,
  })
  const refresh = () => void qc.invalidateQueries({ queryKey: [QUERY_KEY] })

  const deleteMut = useMutation({
    mutationFn: notifyApi.deleteNotifyChannel,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<NotifyChannel>[] = [
    {
      key: 'name',
      title: t('notify.channels.name'),
      render: (r) => (
        <div className='flex flex-wrap items-center gap-1.5'>
          <span className='font-medium'>{r.name}</span>
          {r.inherited ? (
            <Badge variant='secondary'>
              {t('notify.scope.platformFallback')}
            </Badge>
          ) : (
            r.isDefault && (
              <Badge variant='default'>{t('storages.defaultBadge')}</Badge>
            )
          )}
        </div>
      ),
    },
    {
      key: 'code',
      title: t('notify.channels.code'),
      render: (r) => <code className='text-xs'>{r.code}</code>,
    },
    {
      key: 'channelType',
      title: t('notify.channelType'),
      render: (r) => (
        <Badge variant='secondary'>{t(`notify.types.${r.channelType}`)}</Badge>
      ),
    },
    {
      key: 'driver',
      title: t('notify.channels.driver'),
      render: (r) => <Badge variant='outline'>{r.driver}</Badge>,
    },
    {
      key: 'target',
      title: t('storages.target'),
      render: (r) =>
        r.inherited ? (
          <span className='text-xs text-muted-foreground'>
            {t('notify.channels.managedByPlatform')}
          </span>
        ) : (
          <div className='flex flex-wrap items-center gap-1.5'>
            <span className='font-mono text-xs text-muted-foreground'>
              {r.host
                ? `${r.host}:${r.port}`
                : r.endpoint || r.from || 'console'}
            </span>
            {r.signName && (
              <Badge variant='outline'>
                {t('notify.signNameBadge', { name: r.signName })}
              </Badge>
            )}
          </div>
        ),
    },
    {
      key: 'status',
      title: t('common.status'),
      render: (r) => <StatusBadge status={r.status} />,
    },
    {
      key: 'createdAt',
      title: t('common.createdAt'),
      render: (r) => formatDateTime(r.createdAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) =>
        r.inherited ? null : (
          <div className='flex justify-end gap-1'>
            <Can perm='message:channel:update'>
              <Button
                size='icon'
                variant='ghost'
                title={t('common.edit')}
                onClick={() => setEditing(r)}
              >
                <Pencil className='size-4' />
              </Button>
            </Can>
            {(!r.isDefault || !isPlatform) && (
              <Can perm='message:channel:delete'>
                <ConfirmButton
                  title={t('common.delete')}
                  description={
                    isPlatform
                      ? t('notify.channels.deleteConfirm', { name: r.name })
                      : t('notify.channels.deleteConfirmTenant', {
                          name: r.name,
                        })
                  }
                  destructive
                  onConfirm={() => deleteMut.mutateAsync(r.id)}
                >
                  <Button
                    size='icon'
                    variant='ghost'
                    title={t('common.delete')}
                  >
                    <Trash2 className='size-4 text-destructive' />
                  </Button>
                </ConfirmButton>
              </Can>
            )}
          </div>
        ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('notify.channels.title')}
        description={
          isPlatform
            ? t('notify.channels.description')
            : t('notify.channels.descriptionTenant')
        }
        actions={
          <Can perm='message:channel:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus className='size-4' />
              {t('notify.channels.create')}
            </Button>
          </Can>
        }
      />

      <DataTable
        columns={columns}
        data={data}
        rowKey={(r) => `${r.inherited ? 'p' : 't'}-${r.id}`}
        loading={isFetching}
      />

      {editing !== undefined && (
        <ChannelFormDialog
          item={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            refresh()
          }}
        />
      )}
    </Main>
  )
}
