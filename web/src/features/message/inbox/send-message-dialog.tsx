import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { messageApi, userApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { handleServerError } from '@/lib/handle-server-error'
import { usePermission } from '@/hooks/use-permission'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  MultiSelectField,
  SelectField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'

interface FormValues {
  userIds: string[]
  manualUserIds: string
  category: 'system' | 'notice' | 'security'
  title: string
  content: string
}

function parseManualIds(raw: string): string[] {
  return Array.from(
    new Set(
      raw
        .split(/[\s,，]+/)
        .map((s) => s.trim())
        .filter(Boolean)
    )
  )
}

export function SendMessageDialog({
  onClose,
  onSent,
}: {
  onClose: () => void
  onSent: () => void
}) {
  const { t } = useTranslation()
  const can = usePermission()
  const canListUsers = can('system:user:list')

  const { data: usersPage } = useQuery({
    queryKey: ['users-for-message'],
    queryFn: () => userApi.listUsers({ page: 1, pageSize: 200 }),
    enabled: canListUsers,
  })

  const schema = useMemo(
    () =>
      z
        .object({
          userIds: z.array(z.string()),
          manualUserIds: z.string(),
          category: z.enum(['system', 'notice', 'security']),
          title: z.string().min(1, t('validation.requiredTitle')).max(200),
          content: z
            .string()
            .min(1, t('validation.requiredContent'))
            .max(10000),
        })
        .superRefine((v, ctx) => {
          if (canListUsers) {
            if (v.userIds.length === 0) {
              ctx.addIssue({
                code: 'custom',
                path: ['userIds'],
                message: t('messages.selectRecipients'),
              })
            }
          } else if (parseManualIds(v.manualUserIds).length === 0) {
            ctx.addIssue({
              code: 'custom',
              path: ['manualUserIds'],
              message: t('messages.selectRecipients'),
            })
          }
        }),
    [canListUsers, t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      userIds: [],
      manualUserIds: '',
      category: 'system',
      title: '',
      content: '',
    },
  })

  const mut = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) =>
      messageApi.sendMessage({
        userIds: canListUsers ? v.userIds : parseManualIds(v.manualUserIds),
        category: v.category,
        title: v.title.trim(),
        content: v.content,
      }),
    onSuccess: (res) => {
      toast.success(t('messages.sentSuccess', { count: res.count }))
      onSent()
    },
    onError: (e) => handleServerError(e, form),
  })

  const userOptions = (usersPage?.items ?? []).map((u) => ({
    label: u.nickname ? `${u.nickname} (${u.username})` : u.username,
    value: u.id,
  }))

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t('messages.send')}
      formId='send-message-form'
      submitting={mut.isPending}
    >
      <Form {...form}>
        <form
          id='send-message-form'
          onSubmit={form.handleSubmit((v) => mut.mutate(v))}
          className='grid gap-4'
        >
          {canListUsers ? (
            <MultiSelectField
              control={form.control}
              name='userIds'
              label={t('messages.recipients')}
              required
              options={userOptions}
            />
          ) : (
            <TextField
              control={form.control}
              name='manualUserIds'
              label={t('messages.recipientIdsLabel')}
              placeholder={t('messages.recipientIdsPlaceholder')}
              required
            />
          )}
          <SelectField
            control={form.control}
            name='category'
            label={t('messages.category')}
            options={[
              { label: t('messages.categories.system'), value: 'system' },
              { label: t('messages.categories.notice'), value: 'notice' },
              { label: t('messages.categories.security'), value: 'security' },
            ]}
          />
          <TextField
            control={form.control}
            name='title'
            label={t('messages.subject')}
            required
          />
          <TextareaField
            control={form.control}
            name='content'
            label={t('messages.body')}
            required
          />
        </form>
      </Form>
    </FormDialog>
  )
}
