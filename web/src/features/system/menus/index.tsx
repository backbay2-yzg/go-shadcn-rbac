import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { permissionApi } from '@/api'
import { translateMenu } from '@/i18n'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Permission, PermissionType, Status } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { DynamicIcon } from '@/components/pro/icon-picker'
import {
  FilterBar,
  PageHeader,
  StatusFilterSelect,
} from '@/components/pro/page-header'
import { MenuFormDialog, type MenuFormTarget } from './menu-form-dialog'

const QUERY_KEY = 'permissions'

const TYPE_VARIANT: Record<
  PermissionType,
  'default' | 'secondary' | 'outline'
> = {
  dir: 'outline',
  menu: 'default',
  button: 'secondary',
  link: 'outline',
}

export function MenusPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('all')
  const [applied, setApplied] = useState<{ keyword?: string; status?: Status }>(
    {}
  )
  const [target, setTarget] = useState<MenuFormTarget>()

  const hasFilter = Boolean(applied.keyword || applied.status !== undefined)

  const { data: tree = [], isFetching } = useQuery({
    queryKey: [QUERY_KEY, applied],
    queryFn: () => permissionApi.listPermissions(applied),
  })
  const { data: fullTree = [] } = useQuery({
    queryKey: [QUERY_KEY, 'all'],
    queryFn: () => permissionApi.listPermissions(),
    enabled: Boolean(target) && hasFilter,
  })

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    void qc.invalidateQueries({ queryKey: ['assignable-permissions'] })
    void useAuthStore.getState().load({ skipUnauthorized: true })
  }

  const apply = () =>
    setApplied({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
    })

  const deleteMut = useMutation({
    mutationFn: permissionApi.deletePermission,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<Permission>[] = [
    {
      key: 'title',
      title: t('menus.name'),
      render: (p) => (
        <div className='flex items-center gap-1.5'>
          <DynamicIcon name={p.icon} className='size-4 text-muted-foreground' />
          <span className='font-medium'>
            {translateMenu(p.title, p.i18nKey)}
          </span>
          {p.platformOnly && (
            <Badge variant='outline'>{t('common.platform')}</Badge>
          )}
          {p.feature && <Badge variant='secondary'>{p.feature}</Badge>}
        </div>
      ),
    },
    {
      key: 'type',
      title: t('menus.type'),
      render: (p) => (
        <Badge variant={TYPE_VARIANT[p.type]}>
          {t(`menus.types.${p.type}`)}
        </Badge>
      ),
    },
    {
      key: 'code',
      title: t('menus.code'),
      render: (p) => (p.code ? <code className='text-xs'>{p.code}</code> : '-'),
    },
    {
      key: 'path',
      title: t('menus.path'),
      render: (p) => (p.path ? <code className='text-xs'>{p.path}</code> : '-'),
    },
    { key: 'sort', title: t('common.sort'), width: 'w-16' },
    {
      key: 'visible',
      title: t('menus.visible'),
      width: 'w-16',
      render: (p) =>
        p.type === 'button'
          ? '-'
          : p.visible
            ? t('common.yes')
            : t('common.hidden'),
    },
    {
      key: 'status',
      title: t('common.status'),
      width: 'w-20',
      render: (p) => <StatusBadge status={p.status} />,
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (p) => (
        <div className='flex justify-end gap-1'>
          {(p.type === 'dir' || p.type === 'menu') && (
            <Can perm='system:menu:create'>
              <Button
                variant='ghost'
                size='sm'
                onClick={() =>
                  setTarget({
                    mode: 'create',
                    parentId: p.id,
                    defaultType: p.type === 'dir' ? 'menu' : 'button',
                    platformOnly: p.platformOnly,
                    feature: p.feature,
                  })
                }
              >
                <Plus /> {t('menus.addChild')}
              </Button>
            </Can>
          )}
          <Can perm='system:menu:update'>
            <Button
              variant='ghost'
              size='sm'
              onClick={() => setTarget({ mode: 'edit', item: p })}
            >
              <Pencil /> {t('common.edit')}
            </Button>
          </Can>
          <Can perm='system:menu:delete'>
            <ConfirmButton
              description={t('menus.deleteConfirm', {
                title: translateMenu(p.title, p.i18nKey),
              })}
              onConfirm={() => deleteMut.mutateAsync(p.id)}
            >
              <Button variant='ghost' size='sm' className='text-destructive'>
                <Trash2 /> {t('common.delete')}
              </Button>
            </ConfirmButton>
          </Can>
        </div>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('menus.title')}
        description={t('menus.description')}
        actions={
          <Can perm='system:menu:create'>
            <Button
              onClick={() =>
                setTarget({ mode: 'create', parentId: '0', defaultType: 'dir' })
              }
            >
              <Plus /> {t('menus.create')}
            </Button>
          </Can>
        }
      />
      <FilterBar>
        <Input
          placeholder={t('menus.searchPlaceholder')}
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-60'
        />
        <StatusFilterSelect value={status} onChange={setStatus} />
        <Button onClick={apply}>
          <Search /> {t('common.search')}
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setStatus('all')
            setApplied({})
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={tree}
        rowKey={(p) => p.id}
        getChildren={(p) => p.children}
        defaultExpandDepth={1}
        loading={isFetching}
      />

      {target && (
        <MenuFormDialog
          target={target}
          tree={hasFilter ? fullTree : tree}
          onClose={() => setTarget(undefined)}
          onSaved={() => {
            setTarget(undefined)
            refresh()
          }}
        />
      )}
    </Main>
  )
}
