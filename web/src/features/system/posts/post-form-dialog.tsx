import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { postApi } from '@/api'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Post, Status } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  NumberField,
  StatusField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'

interface FormValues {
  code: string
  name: string
  sort: number
  status: number
  remark: string
}

export function PostFormDialog({
  post,
  onClose,
  onSaved,
}: {
  post: Post | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = !!post

  const schema = useMemo(
    () =>
      z.object({
        code: z
          .string()
          .min(2, t('validation.minChars2'))
          .max(64)
          .regex(/^[a-zA-Z][a-zA-Z0-9_-]*$/, t('validation.postCodePattern')),
        name: z.string().min(1, t('validation.requiredName')).max(64),
        sort: z.number().int(),
        status: z.number(),
        remark: z.string().max(255),
      }),
    [t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      code: post?.code ?? '',
      name: post?.name ?? '',
      sort: post?.sort ?? 0,
      status: post?.status ?? 1,
      remark: post?.remark ?? '',
    },
  })

  const mut = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = {
        code: v.code.trim(),
        name: v.name.trim(),
        sort: v.sort,
        status: v.status as Status,
        remark: v.remark.trim(),
      }
      return isEdit
        ? postApi.updatePost(post.id, body)
        : postApi.createPost(body)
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
      title={isEdit ? t('posts.edit') : t('posts.create')}
      formId='post-form'
      submitting={mut.isPending}
    >
      <Form {...form}>
        <form
          id='post-form'
          onSubmit={form.handleSubmit((v) => mut.mutate(v))}
          className='grid gap-4'
        >
          <TextField
            control={form.control}
            name='code'
            label={t('posts.code')}
            required
          />
          <TextField
            control={form.control}
            name='name'
            label={t('posts.name')}
            required
          />
          <div className='grid grid-cols-2 gap-4'>
            <NumberField
              control={form.control}
              name='sort'
              label={t('common.sort')}
            />
            <StatusField control={form.control} name='status' />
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
