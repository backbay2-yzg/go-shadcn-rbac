import { useMemo } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { permissionApi } from '@/api'
import type { Permission, PermissionType, Status } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import {
  IconField,
  NumberField,
  SelectField,
  StatusField,
  SwitchField,
  TextField,
  TreeSelectField,
} from '@/components/pro/form-fields'
import type { TreeOption } from '@/components/pro/tree-select'

export type MenuFormTarget =
  | {
      mode: 'create'
      parentId: string
      defaultType: PermissionType
      platformOnly?: boolean
      feature?: string
    }
  | { mode: 'edit'; item: Permission }

const TYPE_OPTIONS = [
  { label: '目录', value: 'dir' },
  { label: '菜单', value: 'menu' },
  { label: '按钮', value: 'button' },
  { label: '外链', value: 'link' },
]

const FEATURE_OPTIONS = [
  { label: '无（始终生效）', value: '__none__' },
  { label: '多租户开关 (tenant)', value: 'tenant' },
]

const schema = z
  .object({
    parentId: z.string(),
    type: z.enum(['dir', 'menu', 'button', 'link']),
    title: z.string().min(1, '请输入名称').max(64),
    code: z.string().max(128),
    path: z.string().max(255),
    icon: z.string().max(64),
    sort: z.number(),
    visible: z.boolean(),
    keepAlive: z.boolean(),
    platformOnly: z.boolean(),
    feature: z.string(),
    status: z.number(),
  })
  .superRefine((v, ctx) => {
    if ((v.type === 'menu' || v.type === 'link') && !v.path.trim()) {
      ctx.addIssue({ code: 'custom', path: ['path'], message: '菜单和外链必须填写路径' })
    }
    if (v.type === 'button') {
      if (!v.code.trim()) ctx.addIssue({ code: 'custom', path: ['code'], message: '按钮必须填写权限码' })
      if (!v.parentId || v.parentId === '0')
        ctx.addIssue({ code: 'custom', path: ['parentId'], message: '按钮必须挂在菜单下' })
    }
  })
type FormValues = z.infer<typeof schema>

/** 按当前类型构造可选上级树（目录/菜单/外链挂在目录下，按钮挂在菜单下） */
function buildParentOptions(
  nodes: Permission[],
  type: PermissionType,
  excludeId?: string
): TreeOption[] {
  const out: TreeOption[] = []
  for (const n of nodes) {
    if (n.id === excludeId || n.type === 'button' || n.type === 'link') continue
    if (type === 'button') {
      // 按钮只能挂在 menu 下；目录仍需作为层级容器展示（不可选）
      const children = buildParentOptions(n.children ?? [], type, excludeId)
      if (n.type === 'menu') {
        out.push({ id: n.id, label: n.title })
      } else if (children.length > 0) {
        out.push({ id: n.id, label: n.title, disabled: true, children })
      }
    } else if (n.type === 'dir') {
      out.push({
        id: n.id,
        label: n.title,
        children: buildParentOptions(n.children ?? [], type, excludeId),
      })
    }
  }
  return out
}

export function MenuFormDialog({
  target,
  tree,
  onClose,
  onSaved,
}: {
  target: MenuFormTarget
  tree: Permission[]
  onClose: () => void
  onSaved: () => void
}) {
  const isEdit = target.mode === 'edit'
  const item = isEdit ? target.item : undefined

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      parentId: isEdit ? item!.parentId : target.parentId,
      type: isEdit ? item!.type : target.defaultType,
      title: item?.title ?? '',
      code: item?.code ?? '',
      path: item?.path ?? '',
      icon: item?.icon ?? '',
      sort: item?.sort ?? 0,
      visible: item?.visible ?? true,
      keepAlive: item?.keepAlive ?? true,
      platformOnly: isEdit ? item!.platformOnly : (target.platformOnly ?? false),
      feature: (isEdit ? item!.feature : target.feature) || '__none__',
      status: item?.status ?? 1,
    },
  })

  const curType = useWatch({ control: form.control, name: 'type' })
  const parentOptions = useMemo(
    () => buildParentOptions(tree, curType, item?.id),
    [tree, curType, item?.id]
  )

  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = {
        parentId: v.parentId || '0',
        type: v.type,
        title: v.title.trim(),
        code: v.code.trim(),
        path: v.type === 'button' ? '' : v.path.trim(),
        icon: v.type === 'button' ? '' : v.icon,
        sort: v.sort,
        visible: v.visible,
        keepAlive: v.keepAlive,
        platformOnly: v.platformOnly,
        feature: v.feature === '__none__' ? '' : v.feature,
        status: v.status as Status,
      }
      return isEdit
        ? permissionApi.updatePermission(item!.id, body)
        : permissionApi.createPermission(body)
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
      title={isEdit ? '编辑菜单' : '新增菜单'}
      formId='menu-form'
      submitting={mutation.isPending}
      className='sm:max-w-2xl'
    >
      <Form {...form}>
        <form
          id='menu-form'
          onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
          className='grid grid-cols-1 gap-4 sm:grid-cols-2'
        >
          <SelectField control={form.control} name='type' label='类型' required options={TYPE_OPTIONS} />
          <TreeSelectField
            control={form.control}
            name='parentId'
            label='上级菜单'
            required={curType === 'button'}
            options={parentOptions}
            allowRoot={curType === 'button' ? undefined : '顶级（根）'}
          />
          <TextField control={form.control} name='title' label='名称' required />
          <TextField
            control={form.control}
            name='code'
            label='权限码'
            required={curType === 'button'}
            placeholder='如 system:user:list'
          />
          {curType !== 'button' && (
            <>
              <TextField
                control={form.control}
                name='path'
                label={curType === 'link' ? '外链地址' : '路由路径'}
                required={curType === 'menu' || curType === 'link'}
                placeholder={curType === 'link' ? 'https://...' : '/system/users'}
              />
              <IconField control={form.control} name='icon' label='图标' />
            </>
          )}
          <NumberField control={form.control} name='sort' label='排序' />
          <StatusField control={form.control} name='status' />
          <SelectField
            control={form.control}
            name='feature'
            label='依赖功能开关'
            options={FEATURE_OPTIONS}
          />
          <SwitchField
            control={form.control}
            name='platformOnly'
            label='仅平台租户可见'
            description='开启后无法分配给租户套餐'
          />
          {curType !== 'button' && (
            <>
              <SwitchField control={form.control} name='visible' label='在侧边栏显示' />
              <SwitchField control={form.control} name='keepAlive' label='标签页缓存' />
            </>
          )}
        </form>
      </Form>
    </FormDialog>
  )
}
