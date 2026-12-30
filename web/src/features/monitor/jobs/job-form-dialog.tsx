import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { jobApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Job, Status } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  SelectField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'

interface FormValues {
  name: string
  handler: string
  cronExpr: string
  param: string
  status: number
  remark: string
}

export function JobFormDialog({
  job,
  onClose,
  onSaved,
}: {
  job: Job | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = !!job
  const { data: handlers = [] } = useQuery({
    queryKey: ['job-handlers'],
    queryFn: jobApi.listJobHandlers,
  })

  const schema = useMemo(
    () =>
      z.object({
        name: z.string().min(1, t('validation.requiredName')).max(64),
        handler: z.string().min(1, t('jobs.selectHandler')).max(64),
        cronExpr: z.string().min(1, t('jobs.cronRequired')).max(64),
        param: z.string().max(512),
        status: z.number(),
        remark: z.string().max(255),
      }),
    [t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: job?.name ?? '',
      handler: job?.handler ?? '',
      cronExpr: job?.cronExpr ?? '0 2 * * *',
      param: job?.param ?? '',
      status: job?.status ?? 1,
      remark: job?.remark ?? '',
    },
  })

  const mut = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = {
        name: v.name.trim(),
        handler: v.handler,
        cronExpr: v.cronExpr.trim(),
        param: v.param.trim(),
        status: v.status as Status,
        remark: v.remark.trim(),
      }
      return isEdit ? jobApi.updateJob(job.id, body) : jobApi.createJob(body)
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
      title={isEdit ? t('jobs.edit') : t('jobs.create')}
      formId='job-form'
      submitting={mut.isPending}
    >
      <Form {...form}>
        <form
          id='job-form'
          onSubmit={form.handleSubmit((v) => mut.mutate(v))}
          className='grid gap-4'
        >
          <TextField
            control={form.control}
            name='name'
            label={t('jobs.name')}
            required
          />
          <SelectField
            control={form.control}
            name='handler'
            label={t('jobs.handler')}
            required
            options={handlers.map((h) => ({
              label: `${h.name} — ${h.description}`,
              value: h.name,
            }))}
          />
          <TextField
            control={form.control}
            name='cronExpr'
            label={t('jobs.cronExpr')}
            placeholder='0 2 * * *'
            required
          />
          <TextField
            control={form.control}
            name='param'
            label={t('jobs.param')}
            placeholder={t('jobs.paramPlaceholder')}
          />
          <SelectField
            control={form.control}
            name='status'
            label={t('common.status')}
            numeric
            options={[
              { label: t('jobs.statusRunning'), value: '1' },
              { label: t('jobs.statusPaused'), value: '2' },
            ]}
          />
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
