import { useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { notifyApi, type NotifyTemplateQuery } from '@/api'
import {
  Pencil,
  Plus,
  Search,
  Send,
  SlidersHorizontal,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { NotifyChannelType, NotifyTemplate, Status } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { formatDateTime } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useListQuery } from '@/hooks/use-list-query'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton, FormDialog } from '@/components/pro/dialogs'
import {
  SelectField,
  StatusField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'
import { FilterBar, PageHeader } from '@/components/pro/page-header'

const QUERY_KEY = 'notify-templates'

interface TemplateFormValues {
  code: string
  locale: 'zh-CN' | 'en-US'
  channelType: NotifyChannelType
  name: string
  subject: string
  content: string
  signName: string
  providerTemplateId: string
  status: number
  remark: string
}

type TemplateDialogState =
  | { mode: 'create' }
  | { mode: 'override'; source: NotifyTemplate }
  | { mode: 'edit'; item: NotifyTemplate }

function TemplateFormDialog({
  state,
  onClose,
  onSaved,
}: {
  state: TemplateDialogState
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = state.mode === 'edit'
  const isOverride = state.mode === 'override'
  const lockIdentity = isOverride || Boolean(isEdit && state.item.overridden)
  const seed =
    state.mode === 'edit'
      ? state.item
      : state.mode === 'override'
        ? state.source
        : null

  const schema = useMemo(
    () =>
      z.object({
        code: z
          .string()
          .min(2, t('validation.minChars2'))
          .max(64)
          .regex(/^[a-z][a-z0-9_]*$/, t('validation.lowerCodePattern')),
        locale: z.enum(['zh-CN', 'en-US']),
        channelType: z.enum(['email', 'sms']),
        name: z.string().min(1, t('validation.requiredName')).max(128),
        subject: z.string().max(200),
        content: z.string().min(1, t('validation.requiredContent')).max(10000),
        signName: z.string().max(64),
        providerTemplateId: z.string().max(128),
        status: z.number(),
        remark: z.string().max(255),
      }),
    [t]
  )
  const form = useForm<TemplateFormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      code: seed?.code ?? '',
      locale: seed?.locale === 'en-US' ? 'en-US' : 'zh-CN',
      channelType: seed?.channelType ?? 'email',
      name: seed?.name ?? '',
      subject: seed?.subject ?? '',
      content: seed?.content ?? '',
      signName: seed?.signName ?? '',
      providerTemplateId: seed?.providerTemplateId ?? '',
      status: isOverride ? 1 : (seed?.status ?? 1),
      remark: seed?.remark ?? '',
    },
  })

  const channelType = useWatch({ control: form.control, name: 'channelType' })

  const mut = useMutation({
    meta: { silent: true },
    mutationFn: (v: TemplateFormValues) => {
      const body = { ...v, status: v.status as Status }
      return state.mode === 'edit'
        ? notifyApi.updateNotifyTemplate(state.item.id, body)
        : notifyApi.createNotifyTemplate(body)
    },
    onSuccess: () => {
      toast.success(isEdit ? t('common.saved') : t('common.created'))
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  const title = isEdit
    ? t('notify.templates.edit')
    : isOverride
      ? t('notify.templates.overrideTitle')
      : t('notify.templates.create')

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={title}
      formId='notify-tpl-form'
      submitting={mut.isPending}
      className='sm:max-w-xl'
    >
      <Form {...form}>
        <form
          id='notify-tpl-form'
          onSubmit={form.handleSubmit((v) => mut.mutate(v))}
          className='grid grid-cols-1 gap-4 sm:grid-cols-2'
        >
          <TextField
            control={form.control}
            name='code'
            label={t('notify.templates.code')}
            required
            disabled={lockIdentity}
          />
          <SelectField
            control={form.control}
            name='locale'
            label={t('common.language')}
            disabled={lockIdentity}
            options={[
              { label: `${t('common.zhCN')} (zh-CN)`, value: 'zh-CN' },
              { label: `${t('common.enUS')} (en-US)`, value: 'en-US' },
            ]}
          />
          <SelectField
            control={form.control}
            name='channelType'
            label={t('notify.channelType')}
            disabled={lockIdentity}
            options={[
              { label: t('notify.types.email'), value: 'email' },
              { label: t('notify.types.sms'), value: 'sms' },
            ]}
          />
          <StatusField control={form.control} name='status' />
          <TextField
            control={form.control}
            name='name'
            label={t('notify.templates.name')}
            required
            className='sm:col-span-2'
          />
          {channelType === 'sms' ? (
            <>
              <TextField
                control={form.control}
                name='signName'
                label={t('notify.templates.signName')}
                placeholder={t('notify.templates.signNamePlaceholder')}
              />
              <TextField
                control={form.control}
                name='providerTemplateId'
                label={t('notify.templates.providerTemplateId')}
                placeholder={t(
                  'notify.templates.providerTemplateIdPlaceholder'
                )}
              />
            </>
          ) : (
            <TextField
              control={form.control}
              name='subject'
              label={t('notify.templates.subject')}
              className='sm:col-span-2'
            />
          )}
          <TextareaField
            control={form.control}
            name='content'
            label={t('notify.templates.content')}
            required
            className='sm:col-span-2'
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

function TestSendDialog({
  tpl,
  onClose,
}: {
  tpl: NotifyTemplate
  onClose: () => void
}) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const schema = useMemo(
    () =>
      z
        .object({
          recipient: z.string().min(1, t('validation.requiredName')).max(191),
          varsJson: z.string(),
        })
        .superRefine((v, ctx) => {
          const raw = v.varsJson.trim()
          if (!raw) return
          try {
            const parsed: unknown = JSON.parse(raw)
            if (
              typeof parsed !== 'object' ||
              parsed === null ||
              Array.isArray(parsed)
            ) {
              ctx.addIssue({
                code: 'custom',
                path: ['varsJson'],
                message: t('validation.invalidJsonObject'),
              })
            }
          } catch {
            ctx.addIssue({
              code: 'custom',
              path: ['varsJson'],
              message: t('validation.invalidJsonObject'),
            })
          }
        }),
    [t]
  )
  const form = useForm<{ recipient: string; varsJson: string }>({
    resolver: zodResolver(schema),
    defaultValues: {
      recipient: '',
      varsJson: '{"code":"123456","minutes":"5"}',
    },
  })
  const mut = useMutation({
    meta: { silent: true },
    mutationFn: (v: { recipient: string; varsJson: string }) => {
      const vars: Record<string, string> = {}
      const raw = v.varsJson.trim()
      if (raw) {
        const parsed = JSON.parse(raw) as Record<string, unknown>
        for (const [k, val] of Object.entries(parsed)) {
          vars[k] = val === null || val === undefined ? '' : String(val)
        }
      }
      return notifyApi.sendNotify({
        templateCode: tpl.code,
        locale:
          tpl.locale === 'en-US'
            ? 'en-US'
            : tpl.locale === 'zh-CN'
              ? 'zh-CN'
              : '',
        recipient: v.recipient.trim(),
        vars,
      })
    },
    onSuccess: () => {
      toast.success(t('notify.testSent'))
      void qc.invalidateQueries({ queryKey: ['notify-logs'] })
      onClose()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={`${t('notify.testSend')} (${tpl.code} · ${tpl.locale})`}
      formId='notify-test-send-form'
      submitting={mut.isPending}
    >
      <Form {...form}>
        <form
          id='notify-test-send-form'
          onSubmit={form.handleSubmit((v) => mut.mutate(v))}
          className='grid gap-4'
        >
          <TextField
            control={form.control}
            name='recipient'
            label={t('notify.recipient')}
            required
          />
          <TextareaField
            control={form.control}
            name='varsJson'
            label={t('notify.varsJson')}
          />
        </form>
      </Form>
    </FormDialog>
  )
}

export function NotifyTemplatesPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const isPlatform = useAuthStore((s) => !!s.me?.tenant.isPlatform)
  const [keyword, setKeyword] = useState('')
  const [channelType, setChannelType] = useState('all')
  const [dialog, setDialog] = useState<TemplateDialogState | null>(null)
  const [testing, setTesting] = useState<NotifyTemplate | null>(null)

  const list = useListQuery<NotifyTemplateQuery, NotifyTemplate>(
    QUERY_KEY,
    notifyApi.listNotifyTemplates,
    {}
  )
  const refresh = () => void qc.invalidateQueries({ queryKey: [QUERY_KEY] })

  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      channelType:
        channelType === 'all' ? undefined : (channelType as NotifyChannelType),
    })

  const deleteMut = useMutation({
    mutationFn: notifyApi.deleteNotifyTemplate,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<NotifyTemplate>[] = [
    {
      key: 'code',
      title: t('notify.templates.code'),
      render: (r) => <code className='text-xs'>{r.code}</code>,
    },
    {
      key: 'locale',
      title: t('common.language'),
      render: (r) => <Badge variant='outline'>{r.locale}</Badge>,
    },
    {
      key: 'channelType',
      title: t('notify.channelType'),
      render: (r) => (
        <Badge variant='secondary'>{t(`notify.types.${r.channelType}`)}</Badge>
      ),
    },
    {
      key: 'name',
      title: t('notify.templates.name'),
      render: (r) => (
        <div className='flex flex-wrap items-center gap-1.5'>
          <span className='font-medium'>{r.name}</span>
          {!isPlatform && r.inherited && (
            <Badge variant='secondary'>
              {t('notify.scope.platformDefault')}
            </Badge>
          )}
          {!isPlatform && !r.inherited && r.overridden && (
            <Badge variant='default'>{t('notify.scope.overridden')}</Badge>
          )}
          {!isPlatform && !r.inherited && !r.overridden && (
            <Badge variant='outline'>{t('notify.scope.tenantCustom')}</Badge>
          )}
        </div>
      ),
    },
    {
      key: 'subject',
      title: t('notify.templates.subjectOrSmsMeta'),
      render: (r) =>
        r.channelType === 'sms' ? (
          r.signName || r.providerTemplateId ? (
            <div className='flex flex-wrap items-center gap-1.5'>
              {r.signName && (
                <Badge variant='outline'>
                  {t('notify.signNameBadge', { name: r.signName })}
                </Badge>
              )}
              {r.providerTemplateId && (
                <code className='text-xs text-muted-foreground'>
                  {r.providerTemplateId}
                </code>
              )}
            </div>
          ) : (
            <span className='text-muted-foreground'>-</span>
          )
        ) : (
          <span>{r.subject || '-'}</span>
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
      render: (r) => (
        <div className='flex justify-end gap-1'>
          <Can perm='message:sendLog:send'>
            <Button
              size='icon'
              variant='ghost'
              title={t('notify.testSend')}
              onClick={() => setTesting(r)}
            >
              <Send className='size-4' />
            </Button>
          </Can>
          {r.inherited ? (
            <Can perm='message:template:create'>
              <Button
                size='icon'
                variant='ghost'
                title={t('notify.templates.override')}
                onClick={() => setDialog({ mode: 'override', source: r })}
              >
                <SlidersHorizontal className='size-4' />
              </Button>
            </Can>
          ) : (
            <>
              <Can perm='message:template:update'>
                <Button
                  size='icon'
                  variant='ghost'
                  title={t('common.edit')}
                  onClick={() => setDialog({ mode: 'edit', item: r })}
                >
                  <Pencil className='size-4' />
                </Button>
              </Can>
              <Can perm='message:template:delete'>
                <ConfirmButton
                  title={t('common.delete')}
                  description={
                    r.overridden
                      ? t('notify.templates.deleteConfirmRevert', {
                          name: r.name,
                        })
                      : t('notify.templates.deleteConfirm', { name: r.name })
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
            </>
          )}
        </div>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('notify.templates.title')}
        description={
          isPlatform
            ? t('notify.templates.description')
            : t('notify.templates.descriptionTenant')
        }
        actions={
          <Can perm='message:template:create'>
            <Button onClick={() => setDialog({ mode: 'create' })}>
              <Plus className='size-4' />
              {t('notify.templates.create')}
            </Button>
          </Can>
        }
      />

      <FilterBar>
        <div className='relative'>
          <Search className='pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground' />
          <Input
            className='w-64 ps-8'
            placeholder={t('notify.templates.searchPlaceholder')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && apply()}
          />
        </div>
        <Select value={channelType} onValueChange={setChannelType}>
          <SelectTrigger className='w-32'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('common.all')}</SelectItem>
            <SelectItem value='email'>{t('notify.types.email')}</SelectItem>
            <SelectItem value='sms'>{t('notify.types.sms')}</SelectItem>
          </SelectContent>
        </Select>
        <Button onClick={apply}>{t('common.search')}</Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setChannelType('all')
            list.search({})
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>

      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(r) => `${r.inherited ? 'p' : 't'}-${r.id}`}
        loading={list.isFetching}
        pagination={list.pagination}
      />

      {dialog && (
        <TemplateFormDialog
          state={dialog}
          onClose={() => setDialog(null)}
          onSaved={() => {
            setDialog(null)
            refresh()
          }}
        />
      )}

      {testing && (
        <TestSendDialog tpl={testing} onClose={() => setTesting(null)} />
      )}
    </Main>
  )
}
