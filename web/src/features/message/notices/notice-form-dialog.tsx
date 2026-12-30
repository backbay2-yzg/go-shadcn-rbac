import { useMemo, useRef, useState } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { fileApi, noticeApi } from '@/api'
import { Paperclip, Upload, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Notice, NoticeAttachment, NoticeType, Status } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Can } from '@/components/auth/can'
import { FormDialog } from '@/components/pro/dialogs'
import {
  SelectField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'
import { SimpleMarkdown } from '@/components/simple-markdown'

const MAX_CONTENT_LENGTH = 65536
const MAX_ATTACHMENTS = 20

interface FormValues {
  title: string
  noticeType: NoticeType
  status: number
  content: string
}

export function NoticeFormDialog({
  notice,
  onClose,
  onSaved,
}: {
  notice: Notice | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = !!notice
  const fileRef = useRef<HTMLInputElement>(null)
  const [attachments, setAttachments] = useState<NoticeAttachment[]>(
    notice?.attachments ?? []
  )

  const schema = useMemo(
    () =>
      z.object({
        title: z.string().min(1, t('validation.requiredName')).max(128),
        noticeType: z.enum(['announcement', 'notice']),
        status: z.number(),
        content: z
          .string()
          .max(
            MAX_CONTENT_LENGTH,
            t('validation.maxChars', { max: MAX_CONTENT_LENGTH })
          ),
      }),
    [t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      title: notice?.title ?? '',
      noticeType: notice?.noticeType ?? 'announcement',
      status: notice?.status ?? 2,
      content: notice?.content ?? '',
    },
  })

  const contentVal = useWatch({ control: form.control, name: 'content' })

  const uploadMut = useMutation({
    mutationFn: (f: File) => fileApi.uploadFile(f, 'notice'),
    onSuccess: (res) => {
      setAttachments((prev) => {
        if (prev.length >= MAX_ATTACHMENTS) {
          toast.error(t('notices.maxAttachments', { count: MAX_ATTACHMENTS }))
          return prev
        }
        return [
          ...prev,
          {
            id: res.id,
            originalName: res.originalName,
            size: res.size,
            mimeType: res.mimeType,
          },
        ]
      })
      toast.success(t('files.uploadSuccess'))
    },
  })

  const saveMut = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = {
        title: v.title.trim(),
        noticeType: v.noticeType,
        content: v.content,
        attachmentIds: attachments.slice(0, MAX_ATTACHMENTS).map((a) => a.id),
        status: v.status as Status,
      }
      return isEdit
        ? noticeApi.updateNotice(notice.id, body)
        : noticeApi.createNotice(body)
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
      title={isEdit ? t('notices.edit') : t('notices.create')}
      formId='notice-form'
      submitting={saveMut.isPending}
      className='sm:max-w-2xl'
    >
      <Form {...form}>
        <form
          id='notice-form'
          onSubmit={form.handleSubmit((v) => saveMut.mutate(v))}
          className='grid gap-4'
        >
          <TextField
            control={form.control}
            name='title'
            label={t('notices.noticeTitle')}
            required
          />
          <div className='grid grid-cols-2 gap-4'>
            <SelectField
              control={form.control}
              name='noticeType'
              label={t('notices.type')}
              options={[
                {
                  label: t('notices.types.announcement'),
                  value: 'announcement',
                },
                { label: t('notices.types.notice'), value: 'notice' },
              ]}
            />
            <SelectField
              control={form.control}
              name='status'
              label={t('common.status')}
              numeric
              options={[
                { label: t('notices.statusPublished'), value: '1' },
                { label: t('notices.statusDraft'), value: '2' },
              ]}
            />
          </div>

          <Tabs defaultValue='edit'>
            <TabsList>
              <TabsTrigger value='edit'>
                {t('notices.markdownEdit')}
              </TabsTrigger>
              <TabsTrigger value='preview'>
                {t('notices.markdownPreview')}
              </TabsTrigger>
            </TabsList>
            <TabsContent value='edit' className='mt-2'>
              <TextareaField
                control={form.control}
                name='content'
                label={t('notices.content')}
                placeholder={t('notices.contentPlaceholder')}
              />
            </TabsContent>
            <TabsContent value='preview' className='mt-2'>
              <div className='min-h-28 rounded-md border bg-muted/20 p-3'>
                {contentVal ? (
                  <SimpleMarkdown content={contentVal} />
                ) : (
                  <span className='text-sm text-muted-foreground'>
                    {t('notices.emptyContent')}
                  </span>
                )}
              </div>
            </TabsContent>
          </Tabs>

          <div className='grid gap-2'>
            <div className='flex items-center justify-between'>
              <span className='text-sm font-medium'>
                {t('notices.attachments')} ({attachments.length}/
                {MAX_ATTACHMENTS})
              </span>
              <Can perm='files:file:upload'>
                <>
                  <input
                    ref={fileRef}
                    type='file'
                    className='hidden'
                    onChange={(e) => {
                      const f = e.target.files?.[0]
                      if (f) {
                        if (attachments.length >= MAX_ATTACHMENTS) {
                          toast.error(
                            t('notices.maxAttachments', {
                              count: MAX_ATTACHMENTS,
                            })
                          )
                        } else {
                          uploadMut.mutate(f)
                        }
                      }
                      e.target.value = ''
                    }}
                  />
                  <Button
                    type='button'
                    size='sm'
                    variant='outline'
                    disabled={
                      uploadMut.isPending ||
                      attachments.length >= MAX_ATTACHMENTS
                    }
                    onClick={() => fileRef.current?.click()}
                  >
                    <Upload className='size-3.5' />
                    {t('notices.addAttachment')}
                  </Button>
                </>
              </Can>
            </div>
            {attachments.length > 0 && (
              <div className='flex flex-wrap gap-2'>
                {attachments.map((att) => (
                  <Badge
                    key={att.id}
                    variant='secondary'
                    className='gap-1.5 py-1'
                  >
                    <Paperclip className='size-3' />
                    <span className='max-w-44 truncate'>
                      {att.originalName}
                    </span>
                    <button
                      type='button'
                      className='hover:text-destructive'
                      onClick={() =>
                        setAttachments((prev) =>
                          prev.filter((x) => x.id !== att.id)
                        )
                      }
                    >
                      <X className='size-3' />
                    </button>
                  </Badge>
                ))}
              </div>
            )}
          </div>
        </form>
      </Form>
    </FormDialog>
  )
}
