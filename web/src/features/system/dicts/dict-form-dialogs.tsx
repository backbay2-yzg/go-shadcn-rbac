import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { dictApi } from '@/api'
import type { DictData, DictType, Status } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  NumberField,
  SelectField,
  StatusField,
  TextareaField,
  TextField,
} from '@/components/pro/form-fields'

const typeSchema = z.object({
  code: z
    .string()
    .min(2, '至少 2 个字符')
    .max(64)
    .regex(/^[a-z][a-z0-9_]*$/, '以小写字母开头，只能包含小写字母、数字、下划线'),
  name: z.string().min(1, '请输入名称').max(64),
  status: z.number(),
  remark: z.string().max(255),
})
type TypeFormValues = z.infer<typeof typeSchema>

export function DictTypeFormDialog({
  item,
  onClose,
  onSaved,
}: {
  item: DictType | null
  onClose: () => void
  onSaved: () => void
}) {
  const isEdit = !!item
  const form = useForm<TypeFormValues>({
    resolver: zodResolver(typeSchema),
    defaultValues: {
      code: item?.code ?? '',
      name: item?.name ?? '',
      status: item?.status ?? 1,
      remark: item?.remark ?? '',
    },
  })
  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: TypeFormValues) => {
      const body = { ...v, status: v.status as Status }
      return isEdit ? dictApi.updateDictType(item.id, body) : dictApi.createDictType(body)
    },
    onSuccess: () => {
      toast.success(isEdit ? '已保存' : '已创建')
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? '编辑字典类型' : '新增字典类型'}
      formId='dict-type-form'
      submitting={mutation.isPending}
    >
      <Form {...form}>
        <form id='dict-type-form' onSubmit={form.handleSubmit((v) => mutation.mutate(v))} className='grid gap-4'>
          <TextField control={form.control} name='name' label='名称' required />
          <TextField control={form.control} name='code' label='编码' required placeholder='如 sys_order_status' />
          <StatusField control={form.control} name='status' />
          <TextareaField control={form.control} name='remark' label='备注' />
        </form>
      </Form>
    </FormDialog>
  )
}

const TAG_OPTIONS = [
  { label: '纯文本', value: '__none__' },
  { label: '默认 (default)', value: 'default' },
  { label: '次要 (secondary)', value: 'secondary' },
  { label: '警示 (destructive)', value: 'destructive' },
  { label: '描边 (outline)', value: 'outline' },
]

const dataSchema = z.object({
  label: z.string().min(1, '请输入标签').max(64),
  value: z.string().min(1, '请输入键值').max(64),
  tagType: z.string(),
  sort: z.number(),
  status: z.number(),
  remark: z.string().max(255),
})
type DataFormValues = z.infer<typeof dataSchema>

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
  const isEdit = !!item
  const form = useForm<DataFormValues>({
    resolver: zodResolver(dataSchema),
    defaultValues: {
      label: item?.label ?? '',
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
        value: v.value,
        tagType: v.tagType === '__none__' ? '' : v.tagType,
        sort: v.sort,
        status: v.status as Status,
        remark: v.remark,
      }
      return isEdit ? dictApi.updateDictData(item.id, body) : dictApi.createDictData(body)
    },
    onSuccess: () => {
      toast.success(isEdit ? '已保存' : '已创建')
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? '编辑字典项' : '新增字典项'}
      formId='dict-data-form'
      submitting={mutation.isPending}
    >
      <Form {...form}>
        <form id='dict-data-form' onSubmit={form.handleSubmit((v) => mutation.mutate(v))} className='grid grid-cols-2 gap-4'>
          <TextField control={form.control} name='label' label='标签' required />
          <TextField control={form.control} name='value' label='键值' required />
          <SelectField control={form.control} name='tagType' label='标签样式' options={TAG_OPTIONS} />
          <NumberField control={form.control} name='sort' label='排序' />
          <StatusField control={form.control} name='status' className='col-span-2' />
          <TextareaField control={form.control} name='remark' label='备注' className='col-span-2' />
        </form>
      </Form>
    </FormDialog>
  )
}
