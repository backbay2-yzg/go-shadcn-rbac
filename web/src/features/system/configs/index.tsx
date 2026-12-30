import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { configApi, type ConfigQuery } from '@/api'
import {
  Pencil,
  Plus,
  RotateCcw,
  Search,
  SlidersHorizontal,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { SysConfigItem } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { formatDateTime } from '@/lib/format'
import { useListQuery } from '@/hooks/use-list-query'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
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
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { ConfigFormDialog, ConfigOverrideDialog } from './config-form-dialogs'

const QUERY_KEY = 'sys-configs'
const GROUPS = ['general', 'security', 'storage', 'audit'] as const

export function ConfigsPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const isPlatform = useAuthStore((s) => !!s.me?.tenant.isPlatform)

  const [keyword, setKeyword] = useState('')
  const [groupName, setGroupName] = useState('all')
  const [editing, setEditing] = useState<SysConfigItem | null | undefined>(
    undefined
  )
  const [overriding, setOverriding] = useState<SysConfigItem>()

  const list = useListQuery<ConfigQuery, SysConfigItem>(
    QUERY_KEY,
    configApi.listConfigs,
    {}
  )
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    void qc.invalidateQueries({ queryKey: ['public-config'] })
  }

  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      groupName: groupName === 'all' ? undefined : groupName,
    })

  const deleteMut = useMutation({
    mutationFn: configApi.deleteConfig,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const resetMut = useMutation({
    mutationFn: configApi.resetTenantConfigOverride,
    onSuccess: () => {
      toast.success(t('configs.resetSuccess'))
      refresh()
    },
  })

  const groupLabel = (g: string) =>
    t(`configs.groups.${g}`, { defaultValue: g })

  const columns: Column<SysConfigItem>[] = [
    {
      key: 'name',
      title: t('configs.name'),
      render: (r) => (
        <div className='flex flex-wrap items-center gap-1.5'>
          <span className='font-medium'>{r.name}</span>
          {r.builtin && <Badge variant='outline'>{t('common.builtin')}</Badge>}
          {isPlatform && r.overridable && (
            <Badge variant='secondary'>{t('configs.overridable')}</Badge>
          )}
          {isPlatform && r.publicVisible && (
            <Badge variant='outline'>{t('configs.publicVisible')}</Badge>
          )}
          {!isPlatform && (
            <Badge variant={r.overridden ? 'default' : 'secondary'}>
              {r.overridden ? t('configs.overridden') : t('configs.inherited')}
            </Badge>
          )}
        </div>
      ),
    },
    {
      key: 'key',
      title: t('configs.key'),
      render: (r) => <code className='text-xs'>{r.key}</code>,
    },
    {
      key: 'groupName',
      title: t('configs.group'),
      render: (r) => groupLabel(r.groupName),
    },
    {
      key: 'valueType',
      title: t('configs.valueType'),
      render: (r) => <code className='text-xs'>{r.valueType}</code>,
    },
    ...(!isPlatform
      ? [
          {
            key: 'globalValue',
            title: t('configs.globalValue'),
            render: (r: SysConfigItem) => (
              <code
                className='block max-w-44 truncate text-xs text-muted-foreground'
                title={r.globalValue}
              >
                {r.globalValue || '-'}
              </code>
            ),
          },
        ]
      : []),
    {
      key: 'effectiveValue',
      title: isPlatform ? t('configs.value') : t('configs.effectiveValue'),
      render: (r) => (
        <code
          className='block max-w-52 truncate text-xs font-medium'
          title={r.effectiveValue}
        >
          {r.effectiveValue || '-'}
        </code>
      ),
    },
    {
      key: 'updatedAt',
      title: t('common.updatedAt'),
      render: (r) => formatDateTime(r.updatedAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) =>
        isPlatform ? (
          <div className='flex justify-end gap-1'>
            <Can perm='system:config:update'>
              <Button variant='ghost' size='sm' onClick={() => setEditing(r)}>
                <Pencil /> {t('common.edit')}
              </Button>
            </Can>
            {!r.builtin && (
              <Can perm='system:config:delete'>
                <ConfirmButton
                  description={t('configs.deleteConfirm', { name: r.name })}
                  onConfirm={() => deleteMut.mutateAsync(r.id)}
                >
                  <Button
                    variant='ghost'
                    size='sm'
                    className='text-destructive'
                  >
                    <Trash2 /> {t('common.delete')}
                  </Button>
                </ConfirmButton>
              </Can>
            )}
          </div>
        ) : (
          <div className='flex justify-end gap-1'>
            <Can perm='system:config:update'>
              <Button
                variant='ghost'
                size='sm'
                onClick={() => setOverriding(r)}
              >
                <SlidersHorizontal /> {t('configs.override')}
              </Button>
              {r.overridden && (
                <ConfirmButton
                  description={t('configs.resetConfirm', { name: r.name })}
                  onConfirm={() => resetMut.mutateAsync(r.id)}
                  destructive={false}
                >
                  <Button variant='ghost' size='sm'>
                    <RotateCcw /> {t('configs.resetDefault')}
                  </Button>
                </ConfirmButton>
              )}
            </Can>
          </div>
        ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('configs.title')}
        description={
          isPlatform
            ? t('configs.descriptionPlatform')
            : t('configs.descriptionTenant')
        }
        actions={
          isPlatform ? (
            <Can perm='system:config:create'>
              <Button onClick={() => setEditing(null)}>
                <Plus /> {t('configs.create')}
              </Button>
            </Can>
          ) : undefined
        }
      />
      <FilterBar>
        <Input
          placeholder={t('configs.searchPlaceholder')}
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-60'
        />
        <Select value={groupName} onValueChange={setGroupName}>
          <SelectTrigger className='w-36'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('configs.allGroups')}</SelectItem>
            {GROUPS.map((g) => (
              <SelectItem key={g} value={g}>
                {groupLabel(g)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button onClick={apply}>
          <Search /> {t('common.search')}
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setGroupName('all')
            list.search({})
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(r) => r.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />

      {editing !== undefined && (
        <ConfigFormDialog
          item={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            refresh()
          }}
        />
      )}
      {overriding && (
        <ConfigOverrideDialog
          item={overriding}
          onClose={() => setOverriding(undefined)}
          onSaved={() => {
            setOverriding(undefined)
            refresh()
          }}
        />
      )}
    </Main>
  )
}
