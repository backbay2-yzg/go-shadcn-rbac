import { useEffect, useMemo, useRef } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { permissionApi } from '@/api'
import { translateMenu } from '@/i18n'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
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

interface FormValues {
  parentId: string
  type: PermissionType
  title: string
  i18nKey: string
  code: string
  path: string
  icon: string
  sort: number
  visible: boolean
  keepAlive: boolean
  platformOnly: boolean
  feature: string
  status: number
}

/** 按当前类型构造可选上级树（目录/菜单/外链挂在目录下，按钮挂在菜单下） */
function buildParentOptions(
  nodes: Permission[],
  type: PermissionType,
  excludeId?: string
): TreeOption[] {
  const out: TreeOption[] = []
  for (const n of nodes) {
    if (n.id === excludeId || n.type === 'button' || n.type === 'link') continue
    const label = translateMenu(n.title, n.i18nKey)
    if (type === 'button') {
      const children = buildParentOptions(n.children ?? [], type, excludeId)
      if (n.type === 'menu') {
        out.push({ id: n.id, label })
      } else if (children.length > 0) {
        out.push({ id: n.id, label, disabled: true, children })
      }
    } else if (n.type === 'dir') {
      out.push({
        id: n.id,
        label,
        children: buildParentOptions(n.children ?? [], type, excludeId),
      })
    }
  }
  return out
}

function collectSelectableIds(
  nodes: TreeOption[],
  out = new Set<string>()
): Set<string> {
  for (const n of nodes) {
    if (!n.disabled) out.add(n.id)
    if (n.children?.length) collectSelectableIds(n.children, out)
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
  const { t } = useTranslation()
  const isEdit = target.mode === 'edit'
  const item = isEdit ? target.item : undefined

  const typeOptions = useMemo(
    () => [
      { label: t('menus.types.dir'), value: 'dir' },
      { label: t('menus.types.menu'), value: 'menu' },
      { label: t('menus.types.button'), value: 'button' },
      { label: t('menus.types.link'), value: 'link' },
    ],
    [t]
  )

  const schema = useMemo(
    () =>
      z
        .object({
          parentId: z.string(),
          type: z.enum(['dir', 'menu', 'button', 'link']),
          title: z.string().min(1, t('validation.requiredName')).max(64),
          i18nKey: z.string().max(128),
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
            ctx.addIssue({
              code: 'custom',
              path: ['path'],
              message: t('validation.menuPathRequired'),
            })
          }
          if (v.type === 'button') {
            if (!v.code.trim())
              ctx.addIssue({
                code: 'custom',
                path: ['code'],
                message: t('validation.buttonCodeRequired'),
              })
            if (!v.parentId || v.parentId === '0')
              ctx.addIssue({
                code: 'custom',
                path: ['parentId'],
                message: t('validation.buttonParentRequired'),
              })
          }
        }),
    [t]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      parentId: isEdit ? item!.parentId : target.parentId,
      type: isEdit ? item!.type : target.defaultType,
      title: item?.title ?? '',
      i18nKey: item?.i18nKey ?? '',
      code: item?.code ?? '',
      path: item?.path ?? '',
      icon: item?.icon ?? '',
      sort: item?.sort ?? 0,
      visible: item?.visible ?? true,
      keepAlive: item?.keepAlive ?? true,
      platformOnly: isEdit
        ? item!.platformOnly
        : (target.platformOnly ?? false),
      feature: (isEdit ? item!.feature : target.feature) || '__none__',
      status: item?.status ?? 1,
    },
  })

  const curType = useWatch({ control: form.control, name: 'type' })
  const parentOptions = useMemo(
    () => buildParentOptions(tree, curType, item?.id),
    [tree, curType, item?.id]
  )
  const prevTypeRef = useRef<PermissionType>(curType)
  useEffect(() => {
    if (prevTypeRef.current === curType) return
    prevTypeRef.current = curType
    const currentParentId = form.getValues('parentId')
    const validIds = collectSelectableIds(parentOptions)
    if (curType !== 'button') validIds.add('0')
    if (!currentParentId || !validIds.has(currentParentId)) {
      form.setValue('parentId', curType === 'button' ? '' : '0')
    }
  }, [curType, parentOptions, form])
  const featureOptions = useMemo(() => {
    const base = [
      { label: t('menus.featureNone'), value: '__none__' },
      { label: t('menus.featureTenant'), value: 'tenant' },
      { label: t('menus.featureNotice'), value: 'notice' },
      { label: t('menus.featureJob'), value: 'job' },
      { label: t('menus.featureServerMonitor'), value: 'server-monitor' },
      { label: t('menus.featureMessage'), value: 'message' },
      { label: t('menus.featureNotify'), value: 'notify' },
      { label: t('menus.featureSocial'), value: 'social' },
      { label: t('menus.featureMfa'), value: 'mfa' },
      { label: t('menus.featureDevtools'), value: 'devtools' },
    ]
    const initial = (isEdit ? item!.feature : target.feature) || ''
    if (!initial || base.some((o) => o.value === initial)) return base
    return [
      ...base,
      { label: t('menus.featureCustom', { name: initial }), value: initial },
    ]
  }, [isEdit, item, target, t])

  const mutation = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = {
        parentId: v.parentId || '0',
        type: v.type,
        title: v.title.trim(),
        i18nKey: v.i18nKey.trim(),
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
      toast.success(isEdit ? t('common.saved') : t('common.created'))
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? t('menus.edit') : t('menus.create')}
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
          <SelectField
            control={form.control}
            name='type'
            label={t('menus.type')}
            required
            options={typeOptions}
          />
          <TreeSelectField
            control={form.control}
            name='parentId'
            label={t('menus.parent')}
            required={curType === 'button'}
            options={parentOptions}
            allowRoot={curType === 'button' ? undefined : t('menus.rootOption')}
          />
          <TextField
            control={form.control}
            name='title'
            label={t('menus.name')}
            required
          />
          <TextField
            control={form.control}
            name='i18nKey'
            label={t('menus.i18nKey')}
            placeholder={t('menus.i18nKeyPlaceholder')}
          />
          <TextField
            control={form.control}
            name='code'
            label={t('menus.code')}
            required={curType === 'button'}
            placeholder={t('menus.codePlaceholder')}
          />
          {curType !== 'button' && (
            <>
              <TextField
                control={form.control}
                name='path'
                label={
                  curType === 'link' ? t('menus.linkUrl') : t('menus.routePath')
                }
                required={curType === 'menu' || curType === 'link'}
                placeholder={
                  curType === 'link' ? 'https://...' : '/system/users'
                }
              />
              <IconField
                control={form.control}
                name='icon'
                label={t('menus.icon')}
              />
            </>
          )}
          <NumberField
            control={form.control}
            name='sort'
            label={t('common.sort')}
          />
          <StatusField control={form.control} name='status' />
          <SelectField
            control={form.control}
            name='feature'
            label={t('menus.feature')}
            options={featureOptions}
          />
          <SwitchField
            control={form.control}
            name='platformOnly'
            label={t('menus.platformOnly')}
            description={t('menus.platformOnlyDesc')}
          />
          {curType !== 'button' && (
            <>
              <SwitchField
                control={form.control}
                name='visible'
                label={t('menus.visibleSwitch')}
              />
              <SwitchField
                control={form.control}
                name='keepAlive'
                label={t('menus.keepAlive')}
              />
            </>
          )}
        </form>
      </Form>
    </FormDialog>
  )
}
